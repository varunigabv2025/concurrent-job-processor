'use strict';
const el = id => document.getElementById(id);
const form = document.querySelector('form');
const button = form.querySelector('button');
let sending = false;
let connected = false;
let timer;
let generation = 0;

function node(tag, text, className = '') {
  const item = document.createElement(tag);
  item.textContent = text;
  item.className = className;
  return item;
}

async function request(url, options = {}) {
  const response = await fetch(url, {...options, signal: AbortSignal.timeout(8000)});
  if (!response.headers.get('content-type')?.includes('application/json')) {
    throw new Error('Unexpected server response. Check the forwarded port.');
  }
  const data = await response.json();
  if (!response.ok) throw new Error(data.error || 'Request failed');
  return data;
}

function render(stats, workers, jobs) {
  el('counts').replaceChildren(...['Pending','Processing','Completed','Failed'].map(status => {
    const card = node('div', status, 'card ' + status);
    card.append(node('b', stats[status]));
    return card;
  }));
  const fail = el('fail');
  if (fail.options.length !== stats.max_attempts + 1) {
    fail.length = 1;
    for (let i = 1; i <= stats.max_attempts; i++) {
      fail.add(new Option(i === stats.max_attempts ? 'Always fail' : 'Fail first ' + i, i));
    }
  }
  el('busy').textContent = workers.filter(w => w.job_id).length + ' / ' + workers.length + ' busy';
  el('workers').replaceChildren(...workers.map(w => {
    const row = node('div', 'Worker ' + w.id, 'worker ' + (w.job_id ? 'Processing' : ''));
    row.append(node('small', (w.job_id || 'Idle') + ' · ' + w.finished + ' finished'));
    return row;
  }));
  const done = stats.Completed + stats.Failed;
  const rate = done ? Math.round(100 * stats.Completed / done) + '% successful' : 'No finished jobs';
  el('stats').textContent = stats.total + ' total · ' + stats.retries + ' retries · ' + rate;
  const rows = jobs.map(j => {
    const tr = document.createElement('tr');
    const status = node('td', '');
    status.append(node('span', j.status, 'pill ' + j.status));
    tr.append(node('td', j.id), node('td', new Date(j.created_at).toLocaleTimeString()),
      node('td', j.type.replace('_', ' ')), node('td', j.payload), status,
      node('td', j.retries), node('td', j.error || j.result || '—', j.error ? 'error' : ''));
    return tr;
  });
  if (!rows.length) {
    const tr = document.createElement('tr');
    const cell = node('td', 'No jobs yet. Submit text above to get started.');
    cell.colSpan = 7;
    tr.append(cell);
    rows.push(tr);
  }
  el('jobs').replaceChildren(...rows);
}

async function refresh() {
  clearTimeout(timer);
  const current = ++generation;
  try {
    const values = await Promise.all(['/stats','/workers','/jobs'].map(path => request(path)));
    if (current !== generation) return;
    render(...values);
    connected = true;
    el('live').textContent = 'Live';
    el('live').className = 'online';
    el('warning').textContent = '';
    el('updated').textContent = 'Updated ' + new Date().toLocaleTimeString();
  } catch (error) {
    if (current !== generation) return;
    connected = false;
    el('live').textContent = 'Offline';
    el('live').className = 'Failed';
    el('warning').textContent = error.message + ' · Data may be stale. Retrying…';
  } finally {
    if (current === generation) {
      button.disabled = !connected || sending;
      timer = setTimeout(refresh, connected ? 1000 : 3000);
    }
  }
}

form.addEventListener('submit', async event => {
  event.preventDefault();
  if (sending || !connected) return;
  sending = true;
  button.disabled = true;
  button.textContent = 'Sending…';
  el('notice').className = '';
  el('notice').textContent = '';
  const body = {type: el('type').value, payload: el('payload').value, fail_first: Number(el('fail').value)};
  try {
    const j = await request('/jobs', {method:'POST', headers:{'Content-Type':'application/json'}, body:JSON.stringify(body)});
    el('notice').textContent = 'Accepted ' + j.id;
    await refresh();
  } catch (error) {
    el('notice').className = 'error';
    el('notice').textContent = error.message;
  } finally {
    sending = false;
    button.textContent = 'Submit job →';
    button.disabled = !connected;
  }
});
refresh();
