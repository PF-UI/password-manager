import './style.css';

// 全局变量：是否已设置主密码
let isMasterPassSet = false;
let isFirstTime = false;

// 页面加载时检查是否是首次使用
async function checkFirstTime() {
    try {
        const firstTime = await window.go.main.App.IsFirstTime();
        isFirstTime = firstTime;
        
        // 更新界面提示文字
        const panel = document.getElementById('master-pass-panel');
        const title = panel.querySelector('h2');
        const input = document.getElementById('master-pass-input');
        const button = panel.querySelector('button');
        
        if (isFirstTime) {
            title.textContent = '设置主密码';
            input.placeholder = '请设置主密码（用于加密所有密码）';
            button.textContent = '确认设置';
        } else {
            title.textContent = '输入主密码';
            input.placeholder = '请输入主密码以解锁应用';
            button.textContent = '解锁';
        }
    } catch (err) {
        console.error('检查首次使用失败：', err);
        // 默认显示设置界面
        isFirstTime = true;
    }
}

// 设置/验证主密码
async function setMasterPass() {
    const pass = document.getElementById('master-pass-input').value;
    if (!pass) {
        alert('请输入主密码！');
        return;
    }
    try {
        // 调用后端 SetMasterPass 方法（会自动验证）
        await window.go.main.App.SetMasterPass(pass);
        isMasterPassSet = true;
        // 切换到主界面
        document.getElementById('master-pass-panel').classList.remove('active');
        document.getElementById('main-panel').classList.add('active');
        // 加载密码列表
        loadPasswords();
        // 清空输入框
        document.getElementById('master-pass-input').value = '';
    } catch (err) {
        alert(`操作失败：${err.message || err}`);
        // 清空输入框
        document.getElementById('master-pass-input').value = '';
    }
}

// 生成随机密码
async function generatePass() {
    try {
        // 生成16位随机密码
        const pass = await window.go.main.App.GenerateRandomPass(16);
        document.getElementById('pass-input').value = pass;
    } catch (err) {
        alert(`生成失败：${err.message || err}`);
    }
}

// 添加密码
async function addPassword() {
    const title = document.getElementById('title-input').value;
    const account = document.getElementById('account-input').value;
    const passwd = document.getElementById('pass-input').value;
    const remark = document.getElementById('remark-input').value;

    if (!title || !account || !passwd) {
        alert('标题、账号、密码不能为空！');
        return;
    }

    try {
        await window.go.main.App.AddPassword(title, account, passwd, remark);
        alert('添加成功！');
        // 清空输入框
        document.getElementById('title-input').value = '';
        document.getElementById('account-input').value = '';
        document.getElementById('pass-input').value = '';
        document.getElementById('remark-input').value = '';
        // 重新加载列表
        loadPasswords();
    } catch (err) {
        alert(`添加失败：${err.message || err}`);
    }
}

// 加载所有密码
async function loadPasswords() {
    try {
        const passwords = await window.go.main.App.GetAllPasswords();
        const list = document.getElementById('password-list');
        list.innerHTML = ''; // 清空列表

        // 确保 passwords 是数组，防止 null 或 undefined
        if (!passwords || !Array.isArray(passwords)) {
            return; // 如果没有数据或不是数组，直接返回
        }

        passwords.forEach(p => {
            const tr = document.createElement('tr');
            // 使用 data 属性存储加密密码和账号，避免在 HTML 中直接嵌入
            tr.innerHTML = `
                <td>${escapeHtml(p.title)}</td>
                <td>${escapeHtml(p.account)}</td>
                <td>${escapeHtml(p.remark || '-')}</td>
                <td>
                    <button class="action-btn copy-account-btn" data-account="${escapeHtml(p.account)}" onclick="copyAccountFromButton(this)">复制账号</button>
                    <button class="action-btn copy-btn" data-enc-pass="${escapeHtml(p.passwd)}" onclick="copyPasswordFromButton(this)">复制密码</button>
                    <button class="action-btn delete-btn" onclick="deletePassword(${p.id})">删除</button>
                </td>
            `;
            list.appendChild(tr);
        });
    } catch (err) {
        console.error('加载密码失败：', err);
        // 不显示错误提示，避免干扰用户体验
        // 如果确实需要提示，可以取消下面的注释
        // alert(`加载失败：${err.message || err}`);
    }
}

// 从按钮的 data 属性中获取账号并复制
async function copyAccountFromButton(button) {
    const account = button.getAttribute('data-account');
    await copyAccount(account);
}

// 复制账号
async function copyAccount(account) {
    try {
        await window.go.main.App.CopyToClipboard(account);
        alert('账号已复制到剪贴板！');
    } catch (err) {
        alert(`复制失败：${err.message || err}`);
    }
}

// 从按钮的 data 属性中获取加密密码并复制
async function copyPasswordFromButton(button) {
    const encPass = button.getAttribute('data-enc-pass');
    await copyPassword(encPass);
}

// 复制密码（先解密再复制）
async function copyPassword(encPass) {
    try {
        // 解密密码
        const plainPass = await window.go.main.App.DecryptPassword(encPass);
        // 复制到剪贴板
        await window.go.main.App.CopyToClipboard(plainPass);
        alert('密码已复制到剪贴板！');
    } catch (err) {
        alert(`复制失败：${err.message || err}`);
    }
}

// 备份数据库
async function backupDatabase() {
    if (!confirm('确定要备份数据库吗？\n将打开文件保存对话框，请选择备份位置。')) {
        return;
    }
    try {
        const backupPath = await window.go.main.App.BackupDatabase();
        if (backupPath) {
            alert(`数据库备份成功！\n备份位置：${backupPath}`);
        }
    } catch (err) {
        // 用户取消备份时，err.message 会包含"用户取消备份"，不需要显示错误
        if (err.message && !err.message.includes('用户取消')) {
            alert(`备份失败：${err.message || err}`);
        }
    }
}

// 删除密码
async function deletePassword(id) {
    if (!confirm('确定要删除这条记录吗？')) {
        return;
    }
    try {
        await window.go.main.App.DeletePassword(id);
        alert('删除成功！');
        loadPasswords();
    } catch (err) {
        alert(`删除失败：${err.message || err}`);
    }
}

// HTML 转义函数，防止 XSS
function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
}

// 显示修改主密码对话框
function showChangePassDialog() {
    const dialog = document.getElementById('change-pass-dialog');
    dialog.style.display = 'flex';
    // 清空输入框
    document.getElementById('old-pass-input').value = '';
    document.getElementById('new-pass-input').value = '';
    document.getElementById('confirm-pass-input').value = '';
}

// 隐藏修改主密码对话框
function hideChangePassDialog() {
    const dialog = document.getElementById('change-pass-dialog');
    dialog.style.display = 'none';
}

// 修改主密码
async function changeMasterPass() {
    const oldPass = document.getElementById('old-pass-input').value;
    const newPass = document.getElementById('new-pass-input').value;
    const confirmPass = document.getElementById('confirm-pass-input').value;

    if (!oldPass || !newPass || !confirmPass) {
        alert('请填写所有字段！');
        return;
    }

    if (newPass !== confirmPass) {
        alert('两次输入的新密码不一致！');
        return;
    }

    if (oldPass === newPass) {
        alert('新密码不能与旧密码相同！');
        return;
    }

    if (!confirm('确定要修改主密码吗？\n修改后所有密码将使用新密钥重新加密。')) {
        return;
    }

    try {
        await window.go.main.App.ChangeMasterPass(oldPass, newPass);
        alert('主密码修改成功！');
        hideChangePassDialog();
    } catch (err) {
        alert(`修改失败：${err.message || err}`);
    }
}

// 页面加载时检查首次使用
checkFirstTime();

// 将函数暴露到全局作用域
window.setMasterPass = setMasterPass;
window.generatePass = generatePass;
window.addPassword = addPassword;
window.copyAccount = copyAccount;
window.copyAccountFromButton = copyAccountFromButton;
window.copyPassword = copyPassword;
window.copyPasswordFromButton = copyPasswordFromButton;
window.deletePassword = deletePassword;
window.backupDatabase = backupDatabase;
window.showChangePassDialog = showChangePassDialog;
window.hideChangePassDialog = hideChangePassDialog;
window.changeMasterPass = changeMasterPass;
