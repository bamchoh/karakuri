// Package appconfig はアプリケーションの設定フォルダを決める。
package appconfig

import (
	"io"
	"os"
	"path/filepath"
	"time"
)

const (
	// dirName は設定フォルダ名（Windows なら %APPDATA%\Karakuri）
	dirName = "Karakuri"
	// legacyDirName は旧名のころの設定フォルダ名。初回だけここから設定を引き継ぐ
	legacyDirName = "PLCSimulator"
	// EnvDir を設定すると、そのフォルダを設定フォルダとして使う（テストや検証用）
	EnvDir = "KARAKURI_CONFIG_DIR"
)

// Dir は設定フォルダのパスを返す（なければ作る）。
// 設定フォルダがまだなく旧フォルダがある場合は、旧フォルダの設定ファイルをコピーして引き継ぐ。
func Dir() (string, error) {
	if dir := os.Getenv(EnvDir); dir != "" {
		return dir, os.MkdirAll(dir, 0755)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return dirIn(base)
}

// Path は設定フォルダ内のファイルのパスを返す
func Path(name string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}

func dirIn(base string) (string, error) {
	dir := filepath.Join(base, dirName)
	if _, err := os.Stat(dir); err == nil {
		return dir, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	migrateLegacy(filepath.Join(base, legacyDirName), dir)
	return dir, nil
}

// migrateLegacy は旧フォルダ直下のファイルを新しいフォルダへコピーする。
// 旧フォルダは残す。コピーに失敗したファイルは既定値で始まるだけなので、エラーは無視する。
func migrateLegacy(legacyDir, dir string) {
	entries, err := os.ReadDir(legacyDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		_ = copyFile(filepath.Join(legacyDir, e.Name()), filepath.Join(dir, e.Name()))
	}
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// SubDir は設定フォルダの中のフォルダ name のパスを返す（なければ作る）。
// まだなく、legacy（以前の置き場所）にフォルダがあれば、中身をまるごとコピーして引き継ぐ（legacy は残す）。
// OPC UA の証明書のストア（pki・pki-client）に使う。以前は exe と同じフォルダにあり、
// 版を上げる（別のフォルダの exe にする）と信頼の一覧を引き継がず、KARAKURI_CONFIG_DIR にも従わなかった（#154 PCP10）
func SubDir(name, legacy string) (string, error) {
	base, err := Dir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, name)
	if _, err := os.Stat(dir); err == nil {
		return dir, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if legacy != "" {
		if st, err := os.Stat(legacy); err == nil && st.IsDir() {
			if err := copyTree(legacy, dir); err != nil {
				return "", err
			}
			return dir, nil
		}
	}
	return dir, os.MkdirAll(dir, 0755)
}

// copyTree は src の中身を dst にコピーする（dst はまだないこと）
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		return copyFile(path, target)
	})
}

// WriteFile は、ファイルをまるごと置き換える。同じフォルダの一時ファイルに書いてから置き換えるので、
// 書いている途中で落ちても、元のファイルか新しいファイルのどちらかが残る（中途半端なファイルにならない。#154 PCP11）
func WriteFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// SetAside は、読めなかったファイルを、上書きされないように別の名前（<名前>.broken-<日時>）に移し、移した先を返す
func SetAside(path string) (string, error) {
	dst := path + ".broken-" + time.Now().Format("20060102-150405")
	return dst, os.Rename(path, dst)
}
