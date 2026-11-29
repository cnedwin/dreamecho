(() => {
  'use strict';
  const nonce = document.currentScript?.dataset.control;
  if (!nonce) throw new Error('Fixture control nonce missing');
  const headers = {'X-DreamEcho-Fixture-Control': nonce};
  const realFetch = window.fetch.bind(window);
  const originalsPath = '/api/dreamecho/v2/image-video/player/originals';
  const journalPrefix = 'dreamecho.image-video.original.v1:';
  const fixtureFlag = 'dreamecho.fixture.journal-access-denied';
  let omitNextSignal = false;
  let blocked = false;
  let deliveredCount = 0;
  const storage = window.sessionStorage;
  const storagePrototype = Storage.prototype;
  const descriptors = Object.fromEntries(['getItem', 'setItem', 'removeItem'].map(name => [name, Object.getOwnPropertyDescriptor(storagePrototype, name)]));
  if (Object.values(descriptors).some(descriptor => !descriptor || typeof descriptor.value !== 'function')) throw new Error('Fixture storage methods unavailable');
  const wrappers = Object.fromEntries(Object.entries(descriptors).map(([name, descriptor]) => [name, function(key, ...args) {
    if (blocked && this === storage && String(key).startsWith(journalPrefix)) throw new DOMException('Fixture storage access denied', 'SecurityError');
    return descriptor.value.call(this, key, ...args);
  }]));
  const installStorage = () => {
    const installed = [];
    try {
      for (const [name, descriptor] of Object.entries(descriptors)) {
        Object.defineProperty(storagePrototype, name, {...descriptor, value: wrappers[name]});
        installed.push(name);
      }
      blocked = true;
    } catch (error) {
      for (const name of installed) Object.defineProperty(storagePrototype, name, descriptors[name]);
      throw error;
    }
  };
  const restoreStorage = () => {
    blocked = false;
    for (const [name, descriptor] of Object.entries(descriptors)) {
      if (Object.getOwnPropertyDescriptor(storagePrototype, name)?.value === wrappers[name]) Object.defineProperty(storagePrototype, name, descriptor);
    }
  };
  const limitStorage = () => {
    if (!blocked) installStorage();
    try { descriptors.setItem.value.call(storage, fixtureFlag, '1'); }
    catch (error) { restoreStorage(); throw error; }
  };
  const unlimitStorage = () => {
    descriptors.removeItem.value.call(storage, fixtureFlag);
    restoreStorage();
  };
  if (descriptors.getItem.value.call(storage, fixtureFlag) === '1') installStorage();
  const controlPost = async payload => {
    const response = await realFetch('/dreamecho-fixture/control', {method:'POST', headers:{...headers, 'Content-Type':'application/json'}, body:JSON.stringify(payload), cache:'no-store'});
    if (!response.ok) throw new Error(`控制请求失败 (${response.status})`);
  };
  window.fetch = function(input, init) {
    let url;
    try { url = new URL(input instanceof Request ? input.url : input, window.location.href); } catch { return realFetch(input, init); }
    if (!omitNextSignal || url.origin !== window.location.origin || url.pathname !== originalsPath || url.search) return realFetch(input, init);
    omitNextSignal = false;
    return realFetch(input, {...init, signal:null}).then(async response => {
      const body = await response.clone().arrayBuffer();
      const digest = await crypto.subtle.digest('SHA-256', body);
      const bodyHash = 'sha256:' + Array.from(new Uint8Array(digest), byte => byte.toString(16).padStart(2, '0')).join('');
      await controlPost({action:'late-original-delivered', status:response.status, bodyHash});
      deliveredCount++;
      return response;
    });
  };
  const initToolbar = () => {
    const bar = document.createElement('div');
    bar.setAttribute('aria-label', '测试控制');
    Object.assign(bar.style, {position:'relative', marginTop:'80px', marginBottom:'100px', boxSizing:'border-box', maxWidth:'100%', padding:'4px', background:'#172235', color:'#fff', font:'12px sans-serif', display:'flex', flexWrap:'wrap', gap:'4px', alignItems:'center'});
    const status = document.createElement('span');
    status.setAttribute('role', 'status');
    Object.assign(status.style, {flexBasis:'100%', overflowWrap:'anywhere'});
    status.textContent = '测试控制准备中';
    let working = false;
    let notice = '';
    const request = async path => {
      const response = await realFetch(path, {headers, cache:'no-store'});
      if (!response.ok) throw new Error(`控制请求失败 (${response.status})`);
      return response.json();
    };
    const update = async () => {
      try {
        const value = await request('/dreamecho-fixture/status');
        status.textContent = `账号: ${String(value.account)} | 网络: ${value.online ? '在线' : '离线'} | 已提交: ${String(value.committed)} | 挂起: ${String(value.held)} | 放行: ${String(value.released)} | 原任务存储: ${blocked ? '受限' : '正常'} | 不可取消响应已到达: ${deliveredCount}${notice ? ' | ' + notice : ''}`;
      } catch { status.textContent = '状态读取失败' + (notice ? ' | ' + notice : ''); }
    };
    const proof = async () => {
      const hashes = [];
      for (let index = 0; index < storage.length; index++) {
        const key = storage.key(index);
        if (key !== null && key.startsWith(journalPrefix)) {
          const raw = storage.getItem(key);
          if (raw !== null) {
            const digest = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(raw));
            hashes.push('sha256:' + Array.from(new Uint8Array(digest), byte => byte.toString(16).padStart(2, '0')).join(''));
          }
        }
      }
      hashes.sort();
      const response = await realFetch('/dreamecho-fixture/storage-proof', {method:'POST', headers:{...headers, 'Content-Type':'application/json'}, body:JSON.stringify({entries:hashes.length, hashes}), cache:'no-store'});
      if (!response.ok) throw new Error(`核对请求失败 (${response.status})`);
    };
    const add = (label, handler) => {
      const button = document.createElement('button');
      button.type = 'button'; button.textContent = label;
      Object.assign(button.style, {font:'12px sans-serif', padding:'4px 6px', margin:'0', maxWidth:'100%', cursor:'pointer'});
      button.addEventListener('click', async () => {
        if (working) return;
        working = true;
        try { await handler(); notice = label + '完成'; }
        catch { notice = label + '失败'; }
        finally { working = false; await update(); }
      });
      bar.appendChild(button);
    };
    const account = (action, name) => async () => {
      const bootstraps = await request('/dreamecho-fixture/bootstraps');
      if (!window.dreamEchoPlayer || !bootstraps[name]) throw new Error('账号连接入口不可用');
      await controlPost({action});
      window.dreamEchoPlayer.connect(bootstraps[name]);
    };
    add('切换账号 A', account('account-a', 'a'));
    add('切换账号 B', account('account-b', 'b'));
    add('恢复网络', () => controlPost({action:'online'}));
    add('断开网络', () => controlPost({action:'offline'}));
    add('不可取消的 A 读取', async () => {
      omitNextSignal = true;
      try { await controlPost({action:'hold-a-original'}); } catch (error) { omitNextSignal = false; throw error; }
    });
    add('放行 A 原件响应', () => controlPost({action:'release-a-original'}));
    add('限制原任务存储', limitStorage);
    add('恢复原任务存储', unlimitStorage);
    add('核对原任务记录', proof);
    bar.appendChild(status); document.body.appendChild(bar);
    void update(); setInterval(() => void update(), 1000);
  };
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', initToolbar, {once:true});
  else initToolbar();
})();
