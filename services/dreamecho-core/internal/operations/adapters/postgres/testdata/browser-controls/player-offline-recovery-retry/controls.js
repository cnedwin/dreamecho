(() => {
  'use strict';
  const nonce = document.currentScript?.dataset.control;
  if (!nonce) throw new Error('Fixture control nonce missing');
  const headers = {'X-DreamEcho-Fixture-Control': nonce};
  const bar = document.createElement('div');
  bar.setAttribute('aria-label', '测试控制');
  Object.assign(bar.style, {position:'relative', marginTop:'80px', marginBottom:'100px', boxSizing:'border-box', maxWidth:'100%', padding:'4px', background:'#172235', color:'#fff', font:'12px sans-serif', display:'flex', flexWrap:'wrap', gap:'4px', alignItems:'center'});
  const status = document.createElement('span');
  status.setAttribute('role', 'status');
  Object.assign(status.style, {flexBasis:'100%', overflowWrap:'anywhere'});
  status.textContent = '测试控制准备中';
  let working = false;
  let notice = '';
  const request = async (path, options = {}) => {
    const response = await fetch(path, {...options, headers:{...headers, ...options.headers}, cache:'no-store'});
    if (!response.ok) throw new Error(`控制请求失败 (${response.status})`);
    return response.json();
  };
  const post = async action => {
    const response = await fetch('/dreamecho-fixture/control', {method:'POST', headers:{...headers, 'Content-Type':'application/json'}, body:JSON.stringify({action}), cache:'no-store'});
    if (!response.ok) throw new Error(`控制请求失败 (${response.status})`);
  };
  const update = async () => {
    try {
      const value = await request('/dreamecho-fixture/status');
      status.textContent = `账号: ${String(value.account)} | 网络: ${value.online ? '在线' : '离线'} | 已提交: ${String(value.committed)} | 挂起: ${String(value.held)} | 放行: ${String(value.released)}${notice ? ' | ' + notice : ''}`;
    } catch { status.textContent = '状态读取失败' + (notice ? ' | ' + notice : ''); }
  };
  const add = (label, action, account) => {
    const button = document.createElement('button');
    button.type = 'button';
    button.textContent = label;
    Object.assign(button.style, {font:'12px sans-serif', padding:'4px 6px', margin:'0', maxWidth:'100%', cursor:'pointer'});
    button.addEventListener('click', async () => {
      if (working) return;
      working = true;
      try {
        if (account) {
          const bootstraps = await request('/dreamecho-fixture/bootstraps');
          if (!window.dreamEchoPlayer || !bootstraps[account]) throw new Error('账号连接入口不可用');
          await post(action);
          window.dreamEchoPlayer.connect(bootstraps[account]);
        } else await post(action);
        notice = label + '完成';
      } catch (error) {
        notice = label + '失败: ' + (error instanceof Error ? error.message : '未知错误');
      } finally { working = false; await update(); }
    });
    bar.appendChild(button);
  };
  add('切换账号 A', 'account-a', 'a');
  add('切换账号 B', 'account-b', 'b');
  add('恢复网络', 'online');
  add('断开网络', 'offline');
  add('挂起 A 原件响应', 'hold-a-original');
  add('放行 A 原件响应', 'release-a-original');
  bar.appendChild(status);
  document.body.appendChild(bar);
  void update();
  setInterval(() => void update(), 1000);
})();
