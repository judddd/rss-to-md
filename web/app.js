// API 基础 URL
const API_BASE = '/api';

// 状态轮询间隔（毫秒）
const POLL_INTERVAL = 2000;

let statusPollInterval = null;

// 页面加载时初始化
document.addEventListener('DOMContentLoaded', () => {
    loadStatus();
    loadFeeds();
    startStatusPolling();
});

// 加载同步状态
async function loadStatus() {
    try {
        const response = await fetch(`${API_BASE}/status`);
        const status = await response.json();
        updateStatusDisplay(status);
    } catch (error) {
        console.error('加载状态失败:', error);
    }
}

// 更新状态显示
function updateStatusDisplay(status) {
    const isRunningEl = document.getElementById('is-running');
    const lastSyncEl = document.getElementById('last-sync');
    const currentFeedEl = document.getElementById('current-feed');
    const progressEl = document.getElementById('progress');
    const successCountEl = document.getElementById('success-count');
    const failedCountEl = document.getElementById('failed-count');

    isRunningEl.textContent = status.is_running ? '运行中' : '空闲';
    isRunningEl.className = status.is_running ? 'value running' : 'value';

    if (status.last_sync) {
        const lastSync = new Date(status.last_sync);
        lastSyncEl.textContent = lastSync.toLocaleString('zh-CN');
    } else {
        lastSyncEl.textContent = '从未同步';
    }

    currentFeedEl.textContent = status.current_feed || '-';
    
    if (status.total_feeds > 0) {
        progressEl.textContent = `${status.processed}/${status.total_feeds}`;
    } else {
        progressEl.textContent = '-';
    }

    successCountEl.textContent = status.success || 0;
    failedCountEl.textContent = status.failed || 0;

    // 更新按钮状态
    const syncAllBtn = document.getElementById('sync-all-btn');
    const syncIncrementalBtn = document.getElementById('sync-incremental-btn');
    syncAllBtn.disabled = status.is_running;
    syncIncrementalBtn.disabled = status.is_running;
}

// 加载 RSS 源列表
async function loadFeeds() {
    try {
        const response = await fetch(`${API_BASE}/feeds`);
        const feeds = await response.json();
        displayFeeds(feeds);
    } catch (error) {
        console.error('加载 RSS 源失败:', error);
    }
}

// 显示 RSS 源列表
function displayFeeds(feeds) {
    const container = document.getElementById('feeds-container');
    
    if (feeds.length === 0) {
        container.innerHTML = '<div class="card"><p>暂无 RSS 源配置</p></div>';
        return;
    }

    container.innerHTML = feeds.map(feed => `
        <div class="feed-card" onclick="viewFeedFiles('${feed.name}')">
            <h3>${escapeHtml(feed.name)}</h3>
            <div class="feed-url">${escapeHtml(feed.url)}</div>
            <div class="feed-meta">
                <span class="file-count">${feed.file_count} 个文件</span>
                <button class="view-files-btn" onclick="event.stopPropagation(); viewFeedFiles('${feed.name}')">
                    查看文件
                </button>
            </div>
        </div>
    `).join('');
}

// 查看 RSS 源的文件列表
async function viewFeedFiles(feedName) {
    try {
        const response = await fetch(`${API_BASE}/feeds/${feedName}?files=true`);
        const files = await response.json();
        showFileModal(feedName, files);
    } catch (error) {
        console.error('加载文件列表失败:', error);
        alert('加载文件列表失败: ' + error.message);
    }
}

// 显示文件列表模态框
function showFileModal(feedName, files) {
    const modal = document.getElementById('feed-detail-modal');
    const modalTitle = document.getElementById('modal-title');
    const modalBody = document.getElementById('modal-body');

    modalTitle.textContent = `RSS 源: ${feedName}`;

    if (files.length === 0) {
        modalBody.innerHTML = '<div class="loading">暂无文件</div>';
    } else {
        modalBody.innerHTML = `
            <ul class="file-list">
                ${files.map(file => `
                    <li class="file-item">
                        <div class="file-title">${escapeHtml(file.path.split('/').pop())}</div>
                        <div class="file-path">${escapeHtml(file.path)}</div>
                        <div class="file-size">大小: ${formatFileSize(file.size)}</div>
                    </li>
                `).join('')}
            </ul>
        `;
    }

    modal.style.display = 'block';
}

// 关闭模态框
function closeModal() {
    const modal = document.getElementById('feed-detail-modal');
    modal.style.display = 'none';
}

// 点击模态框外部关闭
window.onclick = function(event) {
    const modal = document.getElementById('feed-detail-modal');
    if (event.target === modal) {
        closeModal();
    }
}

// 全量同步
async function syncAll() {
    if (confirm('确定要执行全量同步吗？这将同步所有 RSS 源的所有条目。')) {
        try {
            const response = await fetch(`${API_BASE}/sync/all`, {
                method: 'POST'
            });
            const result = await response.json();
            alert(result.message || '全量同步已启动');
            loadStatus();
        } catch (error) {
            console.error('启动全量同步失败:', error);
            alert('启动全量同步失败: ' + error.message);
        }
    }
}

// 增量同步
async function syncIncremental() {
    if (confirm('确定要执行增量同步吗？这将仅同步新增的 RSS 条目。')) {
        try {
            const response = await fetch(`${API_BASE}/sync/incremental`, {
                method: 'POST'
            });
            const result = await response.json();
            alert(result.message || '增量同步已启动');
            loadStatus();
        } catch (error) {
            console.error('启动增量同步失败:', error);
            alert('启动增量同步失败: ' + error.message);
        }
    }
}

// 开始状态轮询
function startStatusPolling() {
    statusPollInterval = setInterval(() => {
        loadStatus();
    }, POLL_INTERVAL);
}

// 停止状态轮询
function stopStatusPolling() {
    if (statusPollInterval) {
        clearInterval(statusPollInterval);
        statusPollInterval = null;
    }
}

// 工具函数：转义 HTML
function escapeHtml(text) {
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
}

// 工具函数：格式化文件大小
function formatFileSize(bytes) {
    if (bytes === 0) return '0 B';
    const k = 1024;
    const sizes = ['B', 'KB', 'MB', 'GB'];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return Math.round(bytes / Math.pow(k, i) * 100) / 100 + ' ' + sizes[i];
}

