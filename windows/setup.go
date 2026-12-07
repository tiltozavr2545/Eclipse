//go:build eclipse_installer

package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	_ "embed"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed payload.zip
var payloadZip []byte

func main() {
	zr, err := zip.NewReader(bytes.NewReader(payloadZip), int64(len(payloadZip)))
	if err != nil {
		fatal("zip reader: %v", err)
	}

	if len(os.Args) > 1 && os.Args[1] == "--inspect" {
		for _, f := range zr.File {
			info := f.FileInfo()
			fmt.Printf("%-10s  %s\n", modeStr(info), f.Name)
		}
		return
	}

	if err := install(zr); err != nil {
		fmt.Fprintf(os.Stderr, "Ошибка: %v\n", err)
		waitEnter()
		os.Exit(1)
	}
	fmt.Println("Установка Eclipse завершена успешно.")
	waitEnter()
}

func install(zr *zip.Reader) error {
	installDir, err := uniqueDir()
	if err != nil {
		return fmt.Errorf("каталог установки: %w", err)
	}
	complete := false
	defer func() {
		if !complete {
			os.RemoveAll(installDir)
		}
	}()

	count := 0
	for _, zf := range zr.File {
		name := strings.TrimSuffix(zf.Name, "/")
		if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:") {
			return fmt.Errorf("небезопасный путь в архиве: %q", zf.Name)
		}
		if !zf.Mode().IsRegular() && !zf.Mode().IsDir() {
			return fmt.Errorf("недопустимый тип файла в архиве: %q", zf.Name)
		}
		dest := filepath.Join(installDir, filepath.FromSlash(name))

		if zf.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		if err := extractFile(zf, dest); err != nil {
			return fmt.Errorf("извлечение %s: %w", zf.Name, err)
		}
		count++
	}

	for _, file := range []string{"Eclipse.cmd", "eclipse-signal.exe", "eclipse-invite.exe", "Sunshine/sunshine.exe", "Moonlight/Moonlight.exe", "AmneziaWG/amneziawg-amd64-3.1.0.msi"} {
		info, err := os.Stat(filepath.Join(installDir, filepath.FromSlash(file)))
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("отсутствует компонент %q", file)
		}
	}
	complete = true
	fmt.Printf("Каталог установки: %s\nДля проверки открой Eclipse.cmd.\nФайлов: %d\n", installDir, count)
	return nil
}

func uniqueDir() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	base := filepath.Join(cache, "Eclipse")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	return os.MkdirTemp(base, "test-")
}

func extractFile(zf *zip.File, dest string) error {
	rc, err := zf.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, rc)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func modeStr(fi os.FileInfo) string {
	if fi.IsDir() {
		return "DIR"
	}
	return "FILE"
}

func waitEnter() {
	fmt.Print("Нажмите Enter для выхода...")
	bufio.NewReader(os.Stdin).ReadBytes('\n')
}

func fatal(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "Ошибка: "+format+"\n", a...)
	waitEnter()
	os.Exit(1)
}
