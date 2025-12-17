package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	_ "github.com/mattn/go-sqlite3"
	"golang.org/x/crypto/scrypt"
)

// App 核心应用结构体
type App struct {
	ctx        context.Context
	db         *sql.DB
	dbPath     string // 数据库文件路径
	encKey     []byte // 加密密钥（从主密码派生）
	masterPass string // 主密码（用户设置）
}

// Password 密码记录结构体
type Password struct {
	ID     int    `json:"id"`
	Title  string `json:"title"`  // 标题（如：微信、GitHub）
	Account string `json:"account"` // 账号
	Passwd string `json:"passwd"`  // 加密后的密码（前端不直接显示）
	Remark string `json:"remark"`  // 备注
}

// NewApp 创建应用实例
func NewApp() *App {
	return &App{}
}

// Startup 应用启动时初始化
func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx

	// 1. 获取本地数据库路径（跨平台）
	appDataDir, err := os.UserConfigDir()
	if err != nil {
		runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
			Type:    runtime.ErrorDialog,
			Title:   "初始化失败",
			Message: fmt.Sprintf("获取数据目录失败：%v", err),
		})
		return
	}

	// 创建应用专用目录
	appDir := filepath.Join(appDataDir, "password-manager")
	os.MkdirAll(appDir, 0755)
	dbPath := filepath.Join(appDir, "passwords.db")
	a.dbPath = dbPath // 保存数据库路径用于备份

	// 2. 初始化数据库
	a.db, err = sql.Open("sqlite3", dbPath)
	if err != nil {
		runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
			Type:    runtime.ErrorDialog,
			Title:   "初始化失败",
			Message: fmt.Sprintf("数据库打开失败：%v", err),
		})
		return
	}

	// 3. 创建密码表
	_, err = a.db.Exec(`
		CREATE TABLE IF NOT EXISTS passwords (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			title TEXT NOT NULL,
			account TEXT NOT NULL,
			passwd TEXT NOT NULL,
			remark TEXT
		)
	`)
	if err != nil {
		runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
			Type:    runtime.ErrorDialog,
			Title:   "初始化失败",
			Message: fmt.Sprintf("创建表失败：%v", err),
		})
		return
	}
}

// HasPasswords 检查数据库中是否有密码记录
func (a *App) HasPasswords() (bool, error) {
	var count int
	err := a.db.QueryRow(`SELECT COUNT(*) FROM passwords`).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// IsFirstTime 检查是否是首次使用（无密码记录）
func (a *App) IsFirstTime() (bool, error) {
	hasPasswords, err := a.HasPasswords()
	if err != nil {
		return false, err
	}
	return !hasPasswords, nil
}

// VerifyMasterPass 验证主密码是否正确
func (a *App) VerifyMasterPass(pass string) (bool, error) {
	// 检查是否有密码记录
	hasPasswords, err := a.HasPasswords()
	if err != nil {
		return false, err
	}

	// 如果没有密码记录，任何密码都可以（首次设置）
	if !hasPasswords {
		return true, nil
	}

	// 有密码记录，需要验证主密码
	// 临时派生密钥
	salt := []byte("password-manager-salt-2025")
	testKey, err := scrypt.Key([]byte(pass), salt, 1<<15, 8, 1, 32)
	if err != nil {
		return false, err
	}

	// 获取一条密码记录进行验证
	var encPass string
	err = a.db.QueryRow(`SELECT passwd FROM passwords LIMIT 1`).Scan(&encPass)
	if err != nil {
		if err == sql.ErrNoRows {
			return true, nil // 没有记录，允许设置
		}
		return false, err
	}

	// 尝试解密验证
	block, err := aes.NewCipher(testKey)
	if err != nil {
		return false, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return false, err
	}

	data, err := base64.StdEncoding.DecodeString(encPass)
	if err != nil {
		return false, err
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return false, fmt.Errorf("加密数据无效")
	}

	nonce, ciphertextBytes := data[:nonceSize], data[nonceSize:]
	_, err = gcm.Open(nil, nonce, ciphertextBytes, nil)

	// 如果解密成功，说明主密码正确
	return err == nil, nil
}

// SetMasterPass 设置主密码（派生加密密钥，带验证）
func (a *App) SetMasterPass(pass string) error {
	// 检查是否已有密码记录
	hasPasswords, err := a.HasPasswords()
	if err != nil {
		return err
	}

	// 如果已有密码记录，需要验证主密码
	if hasPasswords {
		isValid, err := a.VerifyMasterPass(pass)
		if err != nil {
			return fmt.Errorf("验证主密码失败：%v", err)
		}
		if !isValid {
			return fmt.Errorf("主密码错误！无法解密现有数据")
		}
	}

	// 验证通过或首次设置，设置主密码
	a.masterPass = pass
	salt := []byte("password-manager-salt-2025")
	key, err := scrypt.Key([]byte(pass), salt, 1<<15, 8, 1, 32)
	if err != nil {
		return err
	}
	a.encKey = key
	return nil
}

// Encrypt 加密（AES-GCM 模式，带认证，防止篡改）
func (a *App) Encrypt(plaintext string) (string, error) {
	if len(a.encKey) == 0 {
		return "", fmt.Errorf("未设置主密码")
	}

	block, err := aes.NewCipher(a.encKey)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err = io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	// 加密并拼接 nonce（解密时需要）
	ciphertext := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// Decrypt 解密
func (a *App) Decrypt(ciphertext string) (string, error) {
	if len(a.encKey) == 0 {
		return "", fmt.Errorf("未设置主密码")
	}

	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}

	block, err := aes.NewCipher(a.encKey)
	if err != nil {
		return "", err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	nonceSize := gcm.NonceSize()
	if len(data) < nonceSize {
		return "", fmt.Errorf("加密数据无效")
	}

	nonce, ciphertextBytes := data[:nonceSize], data[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertextBytes, nil)
	if err != nil {
		return "", err
	}

	return string(plaintext), nil
}

// AddPassword 添加密码记录
func (a *App) AddPassword(title, account, passwd, remark string) error {
	// 加密密码
	encPass, err := a.Encrypt(passwd)
	if err != nil {
		return err
	}

	_, err = a.db.Exec(`
		INSERT INTO passwords (title, account, passwd, remark)
		VALUES (?, ?, ?, ?)
	`, title, account, encPass, remark)
	return err
}

// GetAllPasswords 获取所有密码记录（仅返回元数据，密码需单独解密）
func (a *App) GetAllPasswords() ([]Password, error) {
	rows, err := a.db.Query(`SELECT id, title, account, passwd, remark FROM passwords`)
	if err != nil {
		return []Password{}, err // 返回空数组而不是 nil
	}
	defer rows.Close()

	var passwords []Password
	for rows.Next() {
		var p Password
		if err := rows.Scan(&p.ID, &p.Title, &p.Account, &p.Passwd, &p.Remark); err != nil {
			return []Password{}, err // 返回空数组而不是 nil
		}
		passwords = append(passwords, p)
	}
	// 确保返回的是数组而不是 nil
	if passwords == nil {
		return []Password{}, nil
	}
	return passwords, nil
}

// DecryptPassword 解密指定密码
func (a *App) DecryptPassword(encPass string) (string, error) {
	return a.Decrypt(encPass)
}

// DeletePassword 删除密码记录
func (a *App) DeletePassword(id int) error {
	_, err := a.db.Exec(`DELETE FROM passwords WHERE id = ?`, id)
	return err
}

// GenerateRandomPass 生成随机强密码
func (a *App) GenerateRandomPass(length int) (string, error) {
	if length < 8 {
		return "", fmt.Errorf("密码长度至少8位")
	}

	// 密码字符集：大小写字母+数字+特殊符号
	chars := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789!@#$%^&*()_+-=[]{}|;:,.<>?"
	max := big.NewInt(int64(len(chars)))

	var pass strings.Builder
	for i := 0; i < length; i++ {
		// 安全随机数
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		pass.WriteByte(chars[n.Int64()])
	}
	return pass.String(), nil
}

// CopyToClipboard 复制文本到剪贴板
func (a *App) CopyToClipboard(text string) error {
	return runtime.ClipboardSetText(a.ctx, text)
}

// BackupDatabase 备份数据库文件
func (a *App) BackupDatabase() (string, error) {
	if a.dbPath == "" {
		return "", fmt.Errorf("数据库路径未设置")
	}

	// 关闭数据库连接以确保文件可复制
	if a.db != nil {
		a.db.Close()
	}

	// 生成备份文件名（带时间戳）
	backupDir, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "选择备份位置",
		DefaultFilename: "passwords_backup.db",
		Filters: []runtime.FileFilter{
			{
				DisplayName: "数据库文件 (*.db)",
				Pattern:     "*.db",
			},
			{
				DisplayName: "所有文件 (*.*)",
				Pattern:     "*.*",
			},
		},
	})

	if err != nil {
		// 如果用户取消，重新打开数据库
		a.db, _ = sql.Open("sqlite3", a.dbPath)
		return "", fmt.Errorf("用户取消备份")
	}

	if backupDir == "" {
		// 如果用户取消，重新打开数据库
		a.db, _ = sql.Open("sqlite3", a.dbPath)
		return "", fmt.Errorf("未选择备份位置")
	}

	// 读取源文件
	sourceFile, err := os.Open(a.dbPath)
	if err != nil {
		// 重新打开数据库
		a.db, _ = sql.Open("sqlite3", a.dbPath)
		return "", fmt.Errorf("打开数据库文件失败：%v", err)
	}
	defer sourceFile.Close()

	// 创建目标文件
	destFile, err := os.Create(backupDir)
	if err != nil {
		// 重新打开数据库
		a.db, _ = sql.Open("sqlite3", a.dbPath)
		return "", fmt.Errorf("创建备份文件失败：%v", err)
	}
	defer destFile.Close()

	// 复制文件内容
	_, err = io.Copy(destFile, sourceFile)
	if err != nil {
		// 重新打开数据库
		a.db, _ = sql.Open("sqlite3", a.dbPath)
		return "", fmt.Errorf("复制文件失败：%v", err)
	}

	// 重新打开数据库连接
	a.db, err = sql.Open("sqlite3", a.dbPath)
	if err != nil {
		return "", fmt.Errorf("重新打开数据库失败：%v", err)
	}

	return backupDir, nil
}

// ChangeMasterPass 修改主密码（重新加密所有数据）
func (a *App) ChangeMasterPass(oldPass, newPass string) error {
	// 1. 验证旧主密码
	isValid, err := a.VerifyMasterPass(oldPass)
	if err != nil {
		return fmt.Errorf("验证旧主密码失败：%v", err)
	}
	if !isValid {
		return fmt.Errorf("旧主密码错误")
	}

	// 2. 用旧密码解密所有数据
	passwords, err := a.GetAllPasswords()
	if err != nil {
		return fmt.Errorf("获取密码列表失败：%v", err)
	}

	if len(passwords) == 0 {
		// 没有密码记录，直接设置新密码
		return a.SetMasterPass(newPass)
	}

	// 临时设置旧密钥用于解密
	oldSalt := []byte("password-manager-salt-2025")
	oldKey, err := scrypt.Key([]byte(oldPass), oldSalt, 1<<15, 8, 1, 32)
	if err != nil {
		return fmt.Errorf("派生旧密钥失败：%v", err)
	}

	// 解密所有密码
	type DecryptedPassword struct {
		ID      int
		Title   string
		Account string
		Passwd  string
		Remark  string
	}

	var decryptedPasswords []DecryptedPassword
	for _, p := range passwords {
		// 使用旧密钥解密
		block, err := aes.NewCipher(oldKey)
		if err != nil {
			return fmt.Errorf("创建加密器失败：%v", err)
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return fmt.Errorf("创建GCM失败：%v", err)
		}
		data, err := base64.StdEncoding.DecodeString(p.Passwd)
		if err != nil {
			return fmt.Errorf("解码失败：%v", err)
		}
		nonceSize := gcm.NonceSize()
		if len(data) < nonceSize {
			return fmt.Errorf("加密数据无效")
		}
		nonce, ciphertextBytes := data[:nonceSize], data[nonceSize:]
		plaintext, err := gcm.Open(nil, nonce, ciphertextBytes, nil)
		if err != nil {
			return fmt.Errorf("解密失败：%v", err)
		}

		decryptedPasswords = append(decryptedPasswords, DecryptedPassword{
			ID:      p.ID,
			Title:   p.Title,
			Account: p.Account,
			Passwd:  string(plaintext),
			Remark:  p.Remark,
		})
	}

	// 3. 设置新主密码
	a.masterPass = newPass
	newSalt := []byte("password-manager-salt-2025")
	newKey, err := scrypt.Key([]byte(newPass), newSalt, 1<<15, 8, 1, 32)
	if err != nil {
		return fmt.Errorf("派生新密钥失败：%v", err)
	}
	a.encKey = newKey

	// 4. 用新密钥重新加密并更新数据库
	for _, dp := range decryptedPasswords {
		encPass, err := a.Encrypt(dp.Passwd)
		if err != nil {
			return fmt.Errorf("重新加密失败：%v", err)
		}

		_, err = a.db.Exec(`
			UPDATE passwords 
			SET passwd = ? 
			WHERE id = ?
		`, encPass, dp.ID)
		if err != nil {
			return fmt.Errorf("更新数据库失败：%v", err)
		}
	}

	return nil
}

// Close 应用关闭时释放资源
func (a *App) Close() {
	if a.db != nil {
		a.db.Close()
	}
}
