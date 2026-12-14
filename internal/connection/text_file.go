package connection

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/pkg/sftp"
)

const TextLimit = 2 << 20

var (
	ErrTextChanged  = errors.New("远端文件已修改")
	ErrSaveUnknown  = errors.New("保存结果未知，请重新核对远端文件")
	ErrTextTooLarge = errors.New("文件超过 2 MiB，请使用下载功能")
)

func validateText(text string) error {
	if len(text) > TextLimit {
		return ErrTextTooLarge
	}
	if !utf8.ValidString(text) || strings.IndexFunc(text, func(r rune) bool {
		return r < 32 && r != '\n' && r != '\r' && r != '\t' && r != '\f'
	}) >= 0 {
		return errors.New("仅支持 UTF-8 文本，请使用下载功能")
	}
	return nil
}

func (f *Files) ReadText(target string) (string, error) {
	text, _, err := f.readText(target)
	return text, err
}

func (f *Files) readText(target string) (string, os.FileInfo, error) {
	if !path.IsAbs(target) || path.Clean(target) != target {
		return "", nil, errors.New("无效的远程文件路径")
	}
	// The browser supplies a canonical directory. Reject a directory that
	// was replaced with a link after the listing was loaded.
	if parent := path.Dir(target); parent != "/" {
		resolved, err := f.RealPath(parent)
		if err != nil {
			return "", nil, err
		}
		if resolved != parent {
			return "", nil, errors.New("远端目录已改变，请重新打开文件")
		}
	}
	info, err := f.Lstat(target)
	if err != nil {
		return "", nil, err
	}
	if !info.Mode().IsRegular() {
		return "", nil, errors.New("不能编辑符号链接或特殊文件")
	}
	if info.Size() > TextLimit {
		return "", nil, ErrTextTooLarge
	}
	in, err := f.Open(target)
	if err != nil {
		return "", nil, err
	}
	defer in.Close()
	b, err := io.ReadAll(io.LimitReader(in, TextLimit+1))
	if err != nil {
		return "", nil, err
	}
	text := string(b)
	if err = validateText(text); err != nil {
		return "", nil, err
	}
	if int64(len(text)) != info.Size() {
		return "", nil, errors.New("读取期间文件大小发生变化，请重试")
	}
	return text, info, nil
}

// SaveText returns the conflicting remote bytes only with ErrTextChanged.
// SFTP v3 cannot make the final comparison and rename one conditional write.
func (f *Files) SaveText(ctx context.Context, target, expected, text string) (remote string, err error) {
	if err = validateText(text); err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if _, ok := f.HasExtension("posix-rename@openssh.com"); !ok {
		return "", errors.New("服务器不支持原子替换，无法保存")
	}
	original, info, err := f.readText(target)
	if err != nil {
		return "", err
	}
	if original != expected {
		return original, ErrTextChanged
	}
	if original == text {
		return "", nil
	}
	owner, ok := info.Sys().(*sftp.FileStat)
	if !ok || info.Mode()&(os.ModeSetuid|os.ModeSetgid|os.ModeSticky) != 0 {
		return "", errors.New("无法保留文件属主、属组或特殊权限")
	}
	tmp := path.Join(path.Dir(target), ".sshub-"+rand.Text()+".partial")
	out, err := f.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			if e := f.Remove(tmp); e != nil && !os.IsNotExist(e) {
				err = fmt.Errorf("%w；临时文件可能保留在 %s", err, tmp)
			}
		}
	}()
	if err = f.Chmod(tmp, 0600); err == nil {
		_, err = io.WriteString(out, text)
	}
	closeErr := out.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	current, err := f.Lstat(tmp)
	if err != nil {
		return "", err
	}
	attrs, ok := current.Sys().(*sftp.FileStat)
	if !ok || !current.Mode().IsRegular() {
		return "", errors.New("无法核实临时文件属性")
	}
	if attrs.UID != owner.UID || attrs.GID != owner.GID {
		if err = f.Chown(tmp, int(owner.UID), int(owner.GID)); err != nil {
			return "", fmt.Errorf("无法保留属主和属组：%w", err)
		}
	}
	if err = f.Chmod(tmp, info.Mode().Perm()); err != nil {
		return "", fmt.Errorf("无法保留权限：%w", err)
	}
	current, err = f.Lstat(tmp)
	if err != nil {
		return "", err
	}
	if !sameTextAttributes(info, current) || current.Size() != int64(len(text)) {
		return "", errors.New("无法保留属主、属组或权限，或临时文件长度异常")
	}
	latest, latestInfo, err := f.readText(target)
	if err != nil {
		return "", err
	}
	if latest != expected {
		return latest, ErrTextChanged
	}
	if !sameTextAttributes(info, latestInfo) {
		return "", errors.New("远端文件属性已改变，请重试")
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if err = f.PosixRename(tmp, target); err != nil {
		var status *sftp.StatusError
		knownFailure := os.IsPermission(err) || os.IsNotExist(err) || errors.As(err, &status) && status.FxCode() != sftp.ErrSSHFxConnectionLost && status.FxCode() != sftp.ErrSSHFxNoConnection
		if !knownFailure || ctx.Err() != nil {
			return "", fmt.Errorf("%w：%v", ErrSaveUnknown, err)
		}
		return "", err
	}
	return "", nil
}

func sameTextAttributes(a, b os.FileInfo) bool {
	x, ok := a.Sys().(*sftp.FileStat)
	y, other := b.Sys().(*sftp.FileStat)
	return ok && other && x.UID == y.UID && x.GID == y.GID && a.Mode() == b.Mode()
}
