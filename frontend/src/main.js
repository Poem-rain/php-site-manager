import './style.css';

import {
  ClearActions,
  ClearSiteLog,
  ConfigPath,
  DefaultMonitorTargets,
  DeleteSite,
  ListActions,
  ListSites,
  ListPortProcesses,
  OpenDirectory,
  OpenSite,
  PickDirectory,
  RestartSite,
  SaveSite,
  StartSite,
  StopSite,
  StopPortProcess,
  StopPortProcesses,
  TailSiteLog,
} from '../wailsjs/go/main/App';

const emptyForm = {
  id: '',
  name: '',
  container: 'php83',
  port: 8000,
  directory: '',
  command: 'php artisan serve --host=0.0.0.0 --port={{port}}',
};

let sites = [];
let selectedId = '';
let monitorProcesses = [];
let selectedMonitorKey = '';
let activeView = 'sites';
let busy = false;

document.querySelector('#app').innerHTML = `
  <main class="shell">
    <header class="topbar">
      <div>
        <h1>PHP Site Manager</h1>
        <p id="configPath">配置加载中...</p>
      </div>
      <nav class="tabs">
        <button id="sitesTab" class="active">站点管理</button>
        <button id="monitorTab">端口监控</button>
      </nav>
      <div class="actions">
        <button id="refreshBtn">刷新</button>
        <button id="newBtn">新增</button>
      </div>
    </header>

    <section id="sitesView" class="workspace">
      <section class="listPane">
        <div class="sectionTitle">
          <strong>站点</strong>
          <span id="summary">0 个配置</span>
        </div>
        <div class="tableWrap">
          <table>
            <thead>
              <tr>
                <th>状态</th>
                <th>名称</th>
                <th>容器</th>
                <th>端口</th>
                <th>进程</th>
                <th>目录</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody id="siteRows"></tbody>
          </table>
        </div>
      </section>

      <aside class="detailPane">
        <div class="sectionTitle">
          <strong id="formTitle">新增站点</strong>
          <span id="statusText">就绪</span>
        </div>

        <form id="siteForm">
          <input id="siteId" type="hidden" />

          <label>
            <span>名称</span>
            <input id="name" autocomplete="off" placeholder="例如 GVA 8000" />
          </label>

          <div class="fieldGrid">
            <label>
              <span>容器</span>
              <input id="container" autocomplete="off" placeholder="php83" />
            </label>
            <label>
              <span>端口</span>
              <input id="port" type="number" min="1" max="65535" />
            </label>
          </div>

          <label>
            <span>项目目录</span>
            <div class="inlineField">
              <input id="directory" autocomplete="off" placeholder="点击「选择」浏览，或手动粘贴绝对路径" />
              <button id="pickDirBtn" type="button" title="选择本机目录">选择</button>
              <button id="openDirBtn" type="button" title="在 Finder 中打开当前目录">打开</button>
            </div>
          </label>

          <label>
            <span>启动命令</span>
            <textarea id="command" rows="4" spellcheck="false"></textarea>
          </label>

          <div class="hint">
            可用变量：<code>{{port}}</code>、<code>{{dir}}</code>、<code>{{container}}</code>
          </div>

          <div class="formActions">
            <button id="saveBtn" type="submit">保存配置</button>
            <button id="startBtn" type="button">启动</button>
            <button id="stopBtn" type="button">关闭</button>
            <button id="restartBtn" type="button">重启</button>
            <button id="logsBtn" type="button">日志</button>
            <button id="deleteBtn" type="button" class="danger">删除</button>
          </div>

          <label class="checkRow">
            <input id="deleteStopFirst" type="checkbox" checked />
            <span>删除配置前先关闭站点</span>
          </label>
        </form>

        <section class="processPane">
          <div class="sectionTitle small">
            <strong>匹配进程</strong>
            <span id="processCount">0 个</span>
          </div>
          <pre id="processList">暂无</pre>
        </section>
      </aside>
    </section>

    <section id="monitorView" class="monitorView hidden">
      <div class="monitorToolbar">
        <label>
          <span>监控目标</span>
          <input id="monitorTargets" autocomplete="off" placeholder="host:3000,5173,8080-8090, php83:8000-8010" />
        </label>
        <div class="monitorHint"><code>host</code> 扫 Mac 本机端口；其他名称按 Docker 容器扫描。</div>
        <div class="monitorActions">
          <button id="monitorRefreshBtn">扫描</button>
          <button id="monitorStopSelectedBtn">关闭选中目标</button>
          <button id="monitorStopAllBtn" class="danger">关闭全部匹配</button>
        </div>
      </div>

      <div class="monitorBody">
        <section class="listPane">
          <div class="sectionTitle">
            <strong>残留进程</strong>
            <span id="monitorSummary">0 个匹配</span>
          </div>
          <div class="tableWrap">
            <table>
              <thead>
                <tr>
                  <th>目标</th>
                  <th>端口</th>
                  <th>PID</th>
                  <th>状态</th>
                  <th>命令</th>
                </tr>
              </thead>
              <tbody id="monitorRows"></tbody>
            </table>
          </div>
        </section>

        <aside class="detailPane">
          <div class="sectionTitle">
            <strong>进程详情</strong>
            <span id="monitorStatusText">就绪</span>
          </div>
          <pre id="monitorDetail">暂无</pre>
        </aside>
      </div>
    </section>

    <footer class="logbar" id="logbar">准备就绪</footer>

    <div id="modalBackdrop" class="modalBackdrop hidden">
      <div class="modalCard" role="dialog" aria-modal="true">
        <p id="modalMessage"></p>
        <div class="modalActions">
          <button id="modalCancelBtn" type="button">取消</button>
          <button id="modalConfirmBtn" type="button" class="danger">确认</button>
        </div>
      </div>
    </div>

    <div id="logsBackdrop" class="modalBackdrop hidden">
      <div class="logCard" role="dialog" aria-modal="true">
        <header class="logHeader">
          <div>
            <strong id="logsTitle">站点日志</strong>
            <span id="logsSubtitle" class="logsSubtitle"></span>
          </div>
          <div class="logTabs">
            <button id="logsRuntimeTab" type="button" class="active">运行日志</button>
            <button id="logsActionsTab" type="button">操作历史</button>
          </div>
          <div class="logHeaderActions">
            <label class="checkRow">
              <input id="logsAutoRefresh" type="checkbox" checked />
              <span>2秒自动刷新</span>
            </label>
            <button id="logsRefreshBtn" type="button">刷新</button>
            <button id="logsClearBtn" type="button" class="danger">清空</button>
            <button id="logsCloseBtn" type="button">关闭</button>
          </div>
        </header>
        <pre id="logsContent">加载中...</pre>
      </div>
    </div>
  </main>
`;

const els = {
  configPath: document.querySelector('#configPath'),
  refreshBtn: document.querySelector('#refreshBtn'),
  newBtn: document.querySelector('#newBtn'),
  sitesTab: document.querySelector('#sitesTab'),
  monitorTab: document.querySelector('#monitorTab'),
  sitesView: document.querySelector('#sitesView'),
  monitorView: document.querySelector('#monitorView'),
  rows: document.querySelector('#siteRows'),
  summary: document.querySelector('#summary'),
  statusText: document.querySelector('#statusText'),
  formTitle: document.querySelector('#formTitle'),
  form: document.querySelector('#siteForm'),
  siteId: document.querySelector('#siteId'),
  name: document.querySelector('#name'),
  container: document.querySelector('#container'),
  port: document.querySelector('#port'),
  directory: document.querySelector('#directory'),
  command: document.querySelector('#command'),
  saveBtn: document.querySelector('#saveBtn'),
  startBtn: document.querySelector('#startBtn'),
  stopBtn: document.querySelector('#stopBtn'),
  restartBtn: document.querySelector('#restartBtn'),
  deleteBtn: document.querySelector('#deleteBtn'),
  openDirBtn: document.querySelector('#openDirBtn'),
  pickDirBtn: document.querySelector('#pickDirBtn'),
  deleteStopFirst: document.querySelector('#deleteStopFirst'),
  modalBackdrop: document.querySelector('#modalBackdrop'),
  modalMessage: document.querySelector('#modalMessage'),
  modalConfirmBtn: document.querySelector('#modalConfirmBtn'),
  modalCancelBtn: document.querySelector('#modalCancelBtn'),
  logsBtn: document.querySelector('#logsBtn'),
  logsBackdrop: document.querySelector('#logsBackdrop'),
  logsTitle: document.querySelector('#logsTitle'),
  logsSubtitle: document.querySelector('#logsSubtitle'),
  logsRuntimeTab: document.querySelector('#logsRuntimeTab'),
  logsActionsTab: document.querySelector('#logsActionsTab'),
  logsAutoRefresh: document.querySelector('#logsAutoRefresh'),
  logsRefreshBtn: document.querySelector('#logsRefreshBtn'),
  logsClearBtn: document.querySelector('#logsClearBtn'),
  logsCloseBtn: document.querySelector('#logsCloseBtn'),
  logsContent: document.querySelector('#logsContent'),
  processCount: document.querySelector('#processCount'),
  processList: document.querySelector('#processList'),
  monitorTargets: document.querySelector('#monitorTargets'),
  monitorRefreshBtn: document.querySelector('#monitorRefreshBtn'),
  monitorStopSelectedBtn: document.querySelector('#monitorStopSelectedBtn'),
  monitorStopAllBtn: document.querySelector('#monitorStopAllBtn'),
  monitorRows: document.querySelector('#monitorRows'),
  monitorSummary: document.querySelector('#monitorSummary'),
  monitorStatusText: document.querySelector('#monitorStatusText'),
  monitorDetail: document.querySelector('#monitorDetail'),
  logbar: document.querySelector('#logbar'),
};

function setBusy(nextBusy, text = '') {
  busy = nextBusy;
  document.querySelectorAll('button, input, textarea').forEach((el) => {
    if (el.id === 'deleteStopFirst') return;
    if (el.id === 'logsAutoRefresh') return;
    if (el.id === 'modalConfirmBtn' || el.id === 'modalCancelBtn') return;
    if (el.closest('#logsBackdrop')) return;
    el.disabled = nextBusy;
  });
  els.statusText.textContent = text || (nextBusy ? '处理中...' : '就绪');
  els.monitorStatusText.textContent = text || (nextBusy ? '处理中...' : '就绪');
}

function uiConfirm(message, { confirmText = '确认', cancelText = '取消', danger = true } = {}) {
  return new Promise((resolve) => {
    els.modalMessage.textContent = message;
    els.modalConfirmBtn.textContent = confirmText;
    els.modalCancelBtn.textContent = cancelText;
    els.modalConfirmBtn.classList.toggle('danger', danger);
    els.modalBackdrop.classList.remove('hidden');
    els.modalConfirmBtn.focus();

    const cleanup = (result) => {
      els.modalBackdrop.classList.add('hidden');
      els.modalConfirmBtn.removeEventListener('click', onConfirm);
      els.modalCancelBtn.removeEventListener('click', onCancel);
      els.modalBackdrop.removeEventListener('click', onBackdrop);
      document.removeEventListener('keydown', onKey);
      resolve(result);
    };
    const onConfirm = () => cleanup(true);
    const onCancel = () => cleanup(false);
    const onBackdrop = (event) => {
      if (event.target === els.modalBackdrop) cleanup(false);
    };
    const onKey = (event) => {
      if (event.key === 'Escape') cleanup(false);
      else if (event.key === 'Enter') cleanup(true);
    };

    els.modalConfirmBtn.addEventListener('click', onConfirm);
    els.modalCancelBtn.addEventListener('click', onCancel);
    els.modalBackdrop.addEventListener('click', onBackdrop);
    document.addEventListener('keydown', onKey);
  });
}

let logsState = {
  open: false,
  siteId: '',
  tab: 'runtime',
  timer: 0,
  loading: false,
};

function openLogs(site) {
  if (!site) return;
  logsState.open = true;
  logsState.siteId = site.id;
  logsState.tab = 'runtime';
  els.logsTitle.textContent = `${site.name} · ${site.container}:${site.port}`;
  els.logsSubtitle.textContent = `日志文件：/tmp/php-site-manager-${site.port}.log`;
  setLogsTab('runtime');
  els.logsBackdrop.classList.remove('hidden');
  loadLogs();
  startLogsAutoRefresh();
}

function closeLogs() {
  logsState.open = false;
  els.logsBackdrop.classList.add('hidden');
  stopLogsAutoRefresh();
}

function setLogsTab(tab) {
  logsState.tab = tab;
  els.logsRuntimeTab.classList.toggle('active', tab === 'runtime');
  els.logsActionsTab.classList.toggle('active', tab === 'actions');
  els.logsClearBtn.textContent = tab === 'runtime' ? '清空日志' : '清空历史';
  els.logsContent.textContent = '加载中...';
  loadLogs();
}

function startLogsAutoRefresh() {
  stopLogsAutoRefresh();
  if (!els.logsAutoRefresh.checked) return;
  logsState.timer = window.setInterval(() => {
    if (logsState.open && !logsState.loading) loadLogs(true);
  }, 2000);
}

function stopLogsAutoRefresh() {
  if (logsState.timer) {
    window.clearInterval(logsState.timer);
    logsState.timer = 0;
  }
}

async function loadLogs(silent = false) {
  if (!logsState.open) return;
  logsState.loading = true;
  const pre = els.logsContent;
  const prevScroll = pre.scrollTop;
  const atBottom = pre.scrollTop + pre.clientHeight >= pre.scrollHeight - 4;
  try {
    if (logsState.tab === 'runtime') {
      const text = await TailSiteLog(logsState.siteId, 500);
      pre.textContent = text || '(暂无内容)';
    } else {
      const entries = await ListActions(200);
      if (!entries.length) {
        pre.textContent = '(暂无操作记录)';
      } else {
        pre.textContent = entries
          .map((e) => `[${e.time}] ${e.action.padEnd(7)} ${e.status.padEnd(5)} ${e.site}${e.detail ? '  -- ' + e.detail : ''}`)
          .join('\n');
      }
    }
    if (atBottom) pre.scrollTop = pre.scrollHeight;
    else if (silent) pre.scrollTop = prevScroll;
  } catch (err) {
    pre.textContent = `加载失败：${err}`;
  } finally {
    logsState.loading = false;
  }
}

async function clearCurrentLog() {
  if (!logsState.open) return;
  const label = logsState.tab === 'runtime' ? '运行日志' : '操作历史';
  if (!(await uiConfirm(`确认清空当前${label}？`, { confirmText: '清空' }))) return;
  try {
    if (logsState.tab === 'runtime') {
      await ClearSiteLog(logsState.siteId);
    } else {
      await ClearActions();
    }
    loadLogs();
  } catch (err) {
    els.logsContent.textContent = `清空失败：${err}`;
  }
}

function log(message) {
  els.logbar.textContent = `[${new Date().toLocaleTimeString()}] ${message}`;
}

function siteFromForm() {
  return {
    id: els.siteId.value.trim(),
    name: els.name.value.trim(),
    container: els.container.value.trim(),
    port: Number(els.port.value),
    directory: els.directory.value.trim(),
    command: els.command.value.trim(),
  };
}

function fillForm(site) {
  const data = site || emptyForm;
  selectedId = data.id || '';
  els.siteId.value = data.id || '';
  els.name.value = data.name || '';
  els.container.value = data.container || 'php83';
  els.port.value = data.port || 8000;
  els.directory.value = data.directory || '';
  els.command.value = data.command || emptyForm.command;
  els.formTitle.textContent = selectedId ? '编辑站点' : '新增站点';
  renderProcesses(site);
  updateActionState();
}

function updateActionState() {
  const hasSelected = Boolean(selectedId);
  els.startBtn.disabled = busy || !hasSelected;
  els.stopBtn.disabled = busy || !hasSelected;
  els.restartBtn.disabled = busy || !hasSelected;
  els.deleteBtn.disabled = busy || !hasSelected;
  els.logsBtn.disabled = busy || !hasSelected;
}

function updateMonitorActionState() {
  const hasSelected = Boolean(selectedMonitorKey);
  els.monitorStopSelectedBtn.disabled = busy || !hasSelected;
  els.monitorStopAllBtn.disabled = busy || monitorProcesses.length === 0;
}

function renderSites(nextSites) {
  sites = nextSites || [];
  els.summary.textContent = `${sites.length} 个配置`;
  els.rows.innerHTML = '';

  for (const site of sites) {
    const tr = document.createElement('tr');
    if (site.id === selectedId) tr.classList.add('selected');
    tr.innerHTML = `
      <td><span class="status ${site.running ? 'running' : 'stopped'}">${site.running ? '运行中' : '已停止'}</span></td>
      <td>${escapeHtml(site.name)}</td>
      <td>${escapeHtml(site.container)}</td>
      <td>${site.port}</td>
      <td>${site.processes?.length || 0}</td>
      <td class="pathCell">${escapeHtml(site.directory)}</td>
      <td><button type="button" class="rowAction" data-port="${site.port}" title="在浏览器打开 http://localhost:${site.port}">访问</button></td>
    `;
    tr.addEventListener('click', () => {
      fillForm(site);
      renderSites(sites);
    });
    const visitBtn = tr.querySelector('.rowAction');
    visitBtn.addEventListener('click', async (event) => {
      event.stopPropagation();
      try {
        await OpenSite(site.port);
        log(`已请求打开 http://localhost:${site.port}`);
      } catch (err) {
        log(`打开站点失败：${err}`);
      }
    });
    els.rows.appendChild(tr);
  }

  const selected = sites.find((site) => site.id === selectedId);
  if (selected) {
    renderProcesses(selected);
  } else if (sites.length && !selectedId) {
    fillForm(sites[0]);
    renderSites(sites);
  } else if (!sites.length) {
    fillForm(null);
  }
}

function switchView(view) {
  activeView = view;
  els.sitesView.style.display = view === 'sites' ? '' : 'none';
  els.monitorView.style.display = view === 'monitor' ? '' : 'none';
  els.sitesView.classList.toggle('hidden', view !== 'sites');
  els.monitorView.classList.toggle('hidden', view !== 'monitor');
  els.sitesTab.classList.toggle('active', view === 'sites');
  els.monitorTab.classList.toggle('active', view === 'monitor');
  els.newBtn.classList.toggle('hidden', view !== 'sites');
  if (view === 'monitor') {
    scanPorts();
  } else if (view === 'sites') {
    refresh();
  }
}

function renderProcesses(site) {
  const processes = site?.processes || [];
  const ownCount = processes.filter((p) => p.dirMatch).length;
  const foreignCount = processes.length - ownCount;
  let summary = `${processes.length} 个`;
  if (foreignCount > 0) summary += `（${foreignCount} 个非本站点）`;
  els.processCount.textContent = summary;
  if (!processes.length) {
    els.processList.textContent = site?.lastError || '暂无';
    return;
  }
  els.processList.textContent = processes
    .map((item) => {
      const tag = item.dirMatch ? '★ 本站点' : '⚠ 端口被其他目录占用';
      const cwdLine = item.cwd ? `cwd: ${item.cwd}` : '';
      return [`PID ${item.pid}  ${item.status}  ${tag}`, item.command, cwdLine]
        .filter(Boolean)
        .join('\n');
    })
    .join('\n\n');
}

async function refresh() {
  if (busy) return;
  if (activeView === 'monitor') {
    await scanPorts();
    return;
  }
  setBusy(true, '刷新中...');
  try {
    renderSites(await ListSites());
    log('刷新完成');
  } catch (err) {
    log(`刷新失败：${err}`);
  } finally {
    setBusy(false);
    updateActionState();
  }
}

function processKey(process) {
  return `${process.container}:${process.port}:${process.pid}`;
}

function renderMonitorProcesses(nextProcesses) {
  monitorProcesses = nextProcesses || [];
  els.monitorSummary.textContent = `${monitorProcesses.length} 个匹配`;
  els.monitorRows.innerHTML = '';

  for (const process of monitorProcesses) {
    const tr = document.createElement('tr');
    const key = processKey(process);
    if (key === selectedMonitorKey) tr.classList.add('selected');
    tr.innerHTML = `
      <td>${escapeHtml(process.container)}</td>
      <td>${process.port}</td>
      <td>${process.pid}</td>
      <td>${escapeHtml(process.status)}</td>
      <td class="commandCell">${escapeHtml(process.command)}</td>
    `;
    tr.addEventListener('click', () => {
      selectedMonitorKey = key;
      renderMonitorProcesses(monitorProcesses);
    });
    els.monitorRows.appendChild(tr);
  }

  const selected = monitorProcesses.find((process) => processKey(process) === selectedMonitorKey);
  if (selected) {
    els.monitorDetail.textContent = [
      `目标: ${selected.container}`,
      `端口: ${selected.port}`,
      `PID: ${selected.pid}`,
      `状态: ${selected.status}`,
      selected.cwd ? `cwd:  ${selected.cwd}` : '',
      '',
      selected.command,
    ].filter((line) => line !== null && line !== undefined).join('\n');
  } else if (monitorProcesses.length) {
    selectedMonitorKey = processKey(monitorProcesses[0]);
    renderMonitorProcesses(monitorProcesses);
    return;
  } else {
    selectedMonitorKey = '';
    els.monitorDetail.textContent = '暂无';
  }
  updateMonitorActionState();
}

async function scanPorts() {
  if (busy) return;
  setBusy(true, '扫描中...');
  const startedAt = performance.now();
  try {
    renderMonitorProcesses(await ListPortProcesses(els.monitorTargets.value));
    log(`端口扫描完成（${Math.round(performance.now() - startedAt)}ms）`);
  } catch (err) {
    log(`端口扫描失败：${err}`);
  } finally {
    setBusy(false);
    updateActionState();
    updateMonitorActionState();
  }
}

async function stopSelectedPort() {
  if (busy || !selectedMonitorKey) return;
  const selected = monitorProcesses.find((process) => processKey(process) === selectedMonitorKey);
  if (!selected) return;
  setBusy(true, '关闭中...');
  try {
    await StopPortProcess(selected.container, selected.port);
    renderMonitorProcesses(await ListPortProcesses(els.monitorTargets.value));
    log(`已关闭 ${selected.container}:${selected.port}`);
  } catch (err) {
    log(`关闭失败：${err}`);
  } finally {
    setBusy(false);
    updateActionState();
    updateMonitorActionState();
  }
}

async function stopAllPorts() {
  if (busy || monitorProcesses.length === 0) return;
  if (!(await uiConfirm('关闭当前监控目标内的全部匹配进程？', { confirmText: '全部关闭' }))) return;
  setBusy(true, '关闭中...');
  try {
    await StopPortProcesses(els.monitorTargets.value);
    renderMonitorProcesses(await ListPortProcesses(els.monitorTargets.value));
    log('已关闭全部匹配进程');
  } catch (err) {
    log(`关闭失败：${err}`);
  } finally {
    setBusy(false);
    updateActionState();
    updateMonitorActionState();
  }
}

async function save(event) {
  event.preventDefault();
  if (busy) return;
  setBusy(true, '保存中...');
  try {
    const formSite = siteFromForm();
    const saved = await SaveSite(formSite);
    renderSites(saved);
    const current = saved.find((site) => site.id === formSite.id)
      || saved.find((site) => site.name === formSite.name && site.port === formSite.port);
    if (current) fillForm(current);
    log('配置已保存');
  } catch (err) {
    log(`保存失败：${err}`);
  } finally {
    setBusy(false);
    updateActionState();
  }
}

async function runAction(actionName, fn) {
  if (busy || !selectedId) return;
  setBusy(true, `${actionName}中...`);
  try {
    renderSites(await fn(selectedId));
    log(`${actionName}完成`);
  } catch (err) {
    log(`${actionName}失败：${err}`);
  } finally {
    setBusy(false);
    updateActionState();
  }
}

async function deleteSelected() {
  if (busy || !selectedId) return;
  const site = sites.find((item) => item.id === selectedId);
  if (!site) return;
  if (!(await uiConfirm(`删除配置「${site.name}」？项目目录不会被删除。`, { confirmText: '删除' }))) return;

  setBusy(true, '删除中...');
  try {
    selectedId = '';
    renderSites(await DeleteSite(site.id, els.deleteStopFirst.checked));
    log('配置已删除');
  } catch (err) {
    log(`删除失败：${err}`);
  } finally {
    setBusy(false);
    updateActionState();
  }
}

function escapeHtml(value) {
  return String(value ?? '')
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#039;');
}

els.refreshBtn.addEventListener('click', refresh);
els.newBtn.addEventListener('click', () => fillForm(null));
els.sitesTab.addEventListener('click', () => switchView('sites'));
els.monitorTab.addEventListener('click', () => switchView('monitor'));
els.form.addEventListener('submit', save);
els.startBtn.addEventListener('click', () => runAction('启动', StartSite));
els.stopBtn.addEventListener('click', () => runAction('关闭', StopSite));
els.restartBtn.addEventListener('click', () => runAction('重启', RestartSite));
els.deleteBtn.addEventListener('click', deleteSelected);
els.logsBtn.addEventListener('click', () => {
  const site = sites.find((s) => s.id === selectedId);
  if (site) openLogs(site);
});
els.logsCloseBtn.addEventListener('click', closeLogs);
els.logsBackdrop.addEventListener('click', (event) => {
  if (event.target === els.logsBackdrop) closeLogs();
});
els.logsRuntimeTab.addEventListener('click', () => setLogsTab('runtime'));
els.logsActionsTab.addEventListener('click', () => setLogsTab('actions'));
els.logsRefreshBtn.addEventListener('click', () => loadLogs());
els.logsClearBtn.addEventListener('click', clearCurrentLog);
els.logsAutoRefresh.addEventListener('change', () => {
  if (els.logsAutoRefresh.checked) startLogsAutoRefresh();
  else stopLogsAutoRefresh();
});
els.monitorRefreshBtn.addEventListener('click', scanPorts);
els.monitorStopSelectedBtn.addEventListener('click', stopSelectedPort);
els.monitorStopAllBtn.addEventListener('click', stopAllPorts);
els.openDirBtn.addEventListener('click', async () => {
  try {
    await OpenDirectory(els.directory.value);
  } catch (err) {
    log(`打开目录失败：${err}`);
  }
});

els.pickDirBtn.addEventListener('click', async () => {
  try {
    const picked = await PickDirectory(els.directory.value);
    if (picked) {
      els.directory.value = picked;
      log(`已选择目录：${picked}`);
    }
  } catch (err) {
    log(`选择目录失败：${err}`);
  }
});

ConfigPath()
  .then((path) => {
    els.configPath.textContent = `配置文件：${path}`;
  })
  .catch(() => {
    els.configPath.textContent = '配置文件：未知';
  });

DefaultMonitorTargets()
  .then((targets) => {
    els.monitorTargets.value = targets;
  })
  .catch(() => {
    els.monitorTargets.value = 'host:3000,5173,8080-8090, php83:8000-8010, php74:7000-7010';
  });

fillForm(null);
switchView('sites');
