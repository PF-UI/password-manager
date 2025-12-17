# 项目启动检查清单

## ✅ 已完成的检查

### 后端检查
- [x] Go 代码编译通过
- [x] 所有依赖已安装（sqlite3, scrypt）
- [x] app.go 包含所有必要方法
- [x] main.go 配置正确

### 前端检查
- [x] 前端依赖已安装（node_modules 存在）
- [x] 前端代码结构完整
- [x] HTML/CSS/JS 文件存在

### 配置检查
- [x] wails.json 配置正确
- [x] package.json 配置正确

## ⚠️ 注意事项

1. **Wails 绑定文件**：运行 `wails dev` 时会自动重新生成 `frontend/wailsjs/go/main/App.js`，包含所有后端方法
2. **首次运行**：首次运行 `wails dev` 可能需要一些时间来：
   - 安装前端依赖（如果需要）
   - 构建前端资源
   - 生成绑定文件
   - 编译 Go 代码

## 🚀 启动步骤

1. 确保在项目根目录：`D:\password-manager\password-manager`
2. 运行启动命令：
   ```bash
   wails dev
   ```
3. 等待应用窗口自动打开

## 🔍 如果遇到问题

- **绑定文件缺失**：运行 `wails dev` 会自动生成
- **前端构建失败**：检查 Node.js 和 npm 是否安装
- **Go 编译失败**：检查 Go 版本和依赖
- **窗口未打开**：查看终端错误信息

