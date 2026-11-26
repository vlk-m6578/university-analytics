const ALPHA = 0.05;

// ---------- Утилиты ----------

function esc(s) {
  return String(s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}

function fmt(x, digits = 2) {
  return (typeof x === 'number' && isFinite(x)) ? x.toFixed(digits) : '—';
}

function fmtP(p) {
  if (typeof p !== 'number' || !isFinite(p)) return '—';
  return p < 0.001 ? '&lt; 0.001' : p.toFixed(4);
}

function fmtPct(share, digits = 1) {
  return (typeof share === 'number' && isFinite(share)) ? `${(share * 100).toFixed(digits)}%` : '—';
}

// Для коэффициентов регрессии: маленькие числа без потери разрядов
function fmtCoef(x) {
  if (typeof x !== 'number' || !isFinite(x)) return '—';
  return Math.abs(x) < 0.01 && x !== 0 ? x.toPrecision(3) : x.toFixed(4);
}

function clamp(v, lo, hi) {
  return Math.max(lo, Math.min(hi, v));
}

function kv(label, value, color) {
  return `
    <div style="display:flex; justify-content:space-between; gap:16px; padding:8px 0; border-bottom:1px solid var(--border);">
      <span style="font-size:13px; color:var(--ink-muted);">${label}</span>
      <span style="font-family:var(--mono); font-weight:600; ${color ? `color:${color};` : ''}">${value}</span>
    </div>`;
}

function emptyBlock(id, text = 'Нет данных') {
  const el = document.getElementById(id);
  if (el) el.innerHTML = `<div style="color:var(--ink-muted); font-size:13px; padding:8px 0;">${text}</div>`;
}

// Интервал со значением и нулевой линией (симметричная шкала вокруг нуля)
function zeroCenteredInterval(lo, hi, point, color) {
  const maxAbs = Math.max(Math.abs(lo), Math.abs(hi), Math.abs(point), 1) * 1.2;
  const pos = v => clamp(((v + maxAbs) / (2 * maxAbs)) * 100, 0, 100);
  const left = pos(lo);
  const width = Math.max(0, pos(hi) - left);
  return `
    <div style="position:relative; height:28px; background:var(--bg-panel); border-radius:6px; overflow:hidden;">
      <div style="position:absolute; top:50%; left:0; width:100%; height:2px; background:var(--border); transform:translateY(-50%);"></div>
      <div style="position:absolute; top:50%; left:${left}%; width:${width}%; height:8px; background:${color}; transform:translateY(-50%); border-radius:4px;"></div>
      <div style="position:absolute; top:50%; left:${pos(point)}%; width:14px; height:14px; background:${color}; border:2px solid var(--bg-card); border-radius:50%; transform:translate(-50%,-50%); z-index:2;"></div>
      <div style="position:absolute; top:0; left:50%; height:100%; width:1.5px; background:#f44336; z-index:1;"></div>
    </div>
    <div style="display:flex; justify-content:space-between; font-size:11px; font-family:var(--mono); color:var(--ink-muted); margin:4px 0 16px;">
      <span>${fmt(-maxAbs, 1)}</span><span style="color:#f44336;">0</span><span>${fmt(maxAbs, 1)}</span>
    </div>`;
}

// Горизонтальная полоса «подпись — шкала 0–100% — значение»
function barRow(label, sub, share, valueText) {
  const w = clamp((share || 0) * 100, 0, 100);
  return `
    <div style="display:grid; grid-template-columns:minmax(90px,150px) 1fr 70px; align-items:center; gap:12px; padding:10px 0; border-bottom:1px solid var(--border);">
      <div>
        <div style="font-size:13px;">${label}</div>
        ${sub ? `<div style="font-size:11px; color:var(--ink-muted); font-family:var(--mono);">${sub}</div>` : ''}
      </div>
      <div style="height:14px; background:var(--bg-panel); border-radius:7px; overflow:hidden;">
        <div style="width:${w}%; height:100%; background:var(--ink); border-radius:7px; transition:width 0.5s ease;"></div>
      </div>
      <div style="font-family:var(--mono); font-weight:600; text-align:right;">${valueText}</div>
    </div>`;
}

// ---------- Базовая симуляция (/api/simulation) ----------

function renderGroups(groups) {
  const el = document.getElementById('groupsContainer');
  if (!el) return;
  el.innerHTML = (groups || []).map(g => `
    <div class="stat-card" style="flex:1; min-width:180px;">
      <div class="stat-value">${fmt(g.mean, 1)}</div>
      <div class="stat-label">${esc(g.name)}</div>
      <div style="font-size:12px; color:var(--ink-muted); margin-top:6px; font-family:var(--mono);">n = ${g.count}</div>
    </div>
  `).join('');
}

function renderBootstrap(b) {
  const el = document.getElementById('bootstrapBlock');
  if (!el) return;
  const color = b.stable ? 'var(--accent-2)' : 'var(--ink-muted)';
  el.innerHTML = `
    ${zeroCenteredInterval(b.ci_low, b.ci_high, b.diff, color)}
    ${kv('Разница средних', fmt(b.diff, 2))}
    ${kv('95% ДИ', `[${fmt(b.ci_low, 2)}; ${fmt(b.ci_high, 2)}]`)}
    ${kv('Доля пересборок, где разница > 0', fmtPct(b.prob_positive))}
  `;
}

function renderPermutation(p) {
  const el = document.getElementById('permutationBlock');
  if (!el) return;
  el.innerHTML = `
    ${kv('Реальное F', fmt(p.f_value, 4))}
    ${kv('p-value (перестановочный)', fmtP(p.p_value), p.significant ? 'var(--accent-2)' : undefined)}
    ${kv('Порог значимости', ALPHA)}
  `;
}

function renderJackknife(j) {
  const el = document.getElementById('jackknifeBlock');
  if (!el) return;
  const share = j.total ? j.significant_count / j.total : 0;
  el.innerHTML = `
    <div style="display:grid; grid-template-columns:repeat(auto-fit, minmax(260px, 1fr)); gap:0 32px;">
      <div>
        ${kv('Базовая разница средних', fmt(j.base_diff, 2))}
        ${kv('Всего пересчётов (n групп 1 + n групп 2)', j.total)}
        ${kv('Значимых (p < 0.05)', `${j.significant_count} из ${j.total} (${fmtPct(share)})`)}
      </div>
      <div>
        ${kv('p-value: минимум', fmtP(j.p_min))}
        ${kv('p-value: максимум', fmtP(j.p_max))}
        ${kv('p-value: среднее ± σ', `${fmt(j.p_mean, 4)} ± ${fmt(j.p_std_dev, 4)}`)}
      </div>
    </div>
  `;
}

function renderPValueHistogram(pValues) {
  const el = document.getElementById('pValueHistogram');
  if (!el) return;

  if (!pValues || !pValues.length) {
    el.innerHTML = '<div style="color:var(--ink-muted); margin:auto;">Нет данных</div>';
    return;
  }

  const BINS = 20;
  const counts = new Array(BINS).fill(0);
  pValues.forEach(v => {
    counts[clamp(Math.floor(v * BINS), 0, BINS - 1)]++;
  });
  const maxCount = Math.max(...counts, 1);

  el.innerHTML = counts.map((count, i) => {
    const h = (count / maxCount) * 250;
    const tick = i % 5 === 0 ? (i / BINS).toFixed(2) : '';
    const endTick = i === BINS - 1
      ? '<span style="position:absolute; right:0; top:6px; white-space:nowrap;">1.00</span>'
      : '';
    return `
      <div style="flex:1 1 0; min-width:0; display:flex; flex-direction:column; justify-content:flex-end; height:100%;">
        <div style="font-size:10px; font-family:var(--mono); text-align:center; margin-bottom:4px; overflow:hidden; min-height:14px;">${count > 0 ? count : ''}</div>
        <div style="width:100%; height:${h}px; background:${i === 0 ? 'var(--accent-2)' : 'var(--ink)'}; border-radius:2px 2px 0 0; transition:height 0.5s ease;"></div>
        <div style="position:relative; height:24px; font-size:10px; font-family:var(--mono); color:var(--ink-muted);">
          <span style="position:absolute; left:0; top:6px; white-space:nowrap;">${tick}</span>${endTick}
        </div>
      </div>`;
  }).join('') + `
    <div style="position:absolute; top:0; bottom:24px; left:5%; width:0; border-left:2px dashed #f44336; pointer-events:none;"></div>
    <div style="position:absolute; top:0; left:5%; margin-left:6px; font-size:11px; font-family:var(--mono); color:#f44336; white-space:nowrap;">порог p = 0.05</div>`;
  el.style.position = 'relative';
}

function renderBase(d) {
  renderGroups(d.groups);
  renderBootstrap(d.bootstrap);
  renderPermutation(d.permutation);
  renderJackknife(d.jackknife);
  renderPValueHistogram(d.jackknife.p_values);
}

// ---------- Расширенная симуляция (/api/simulation/extended) ----------

// bootstrap_tukey: {diff, prob_positive, ci_low, ci_high, tukey_p, iterations}
function renderBootTukey(b) {
  const el = document.getElementById('bootTukeyBlock');
  if (!el) return;
  if (!b) return emptyBlock('bootTukeyBlock');
  const color = (b.ci_low > 0 || b.ci_high < 0) ? 'var(--accent-2)' : 'var(--ink-muted)';
  el.innerHTML = `
    ${zeroCenteredInterval(b.ci_low, b.ci_high, b.diff, color)}
    ${kv('Разница средних', fmt(b.diff, 2))}
    ${kv('95% ДИ', `[${fmt(b.ci_low, 2)}; ${fmt(b.ci_high, 2)}]`)}
    ${kv('Доля пересборок, где разница > 0', fmtPct(b.prob_positive))}
    ${kv('Tukey p-value (исходные данные)', fmtP(b.tukey_p))}
    ${kv('Пересборок', b.iterations)}
  `;
}

// threshold: {threshold, intercept, slope, ci_low, ci_high, iterations, valid_iterations, n}
function renderThreshold(t) {
  const el = document.getElementById('thresholdBlock');
  if (!el) return;
  if (!t) return emptyBlock('thresholdBlock');

  const lo = Math.min(0, t.ci_low, t.threshold);
  const hi = Math.max(300, t.ci_high, t.threshold);
  const span = hi - lo || 1;
  const pos = v => clamp(((v - lo) / span) * 100, 0, 100);
  const left = pos(t.ci_low);
  const width = Math.max(0, pos(t.ci_high) - left);

  el.innerHTML = `
    <div style="display:flex; align-items:baseline; gap:12px; margin-bottom:16px;">
      <span style="font-family:var(--mono); font-size:34px; font-weight:600;">${fmt(t.threshold, 1)}</span>
      <span style="font-size:12px; color:var(--ink-muted); text-transform:uppercase; letter-spacing:1px;">баллов ЦТ/ЦЭ, P = 50%</span>
    </div>
    <div style="position:relative; height:28px; background:var(--bg-panel); border-radius:6px; overflow:hidden;">
      <div style="position:absolute; top:50%; left:0; width:100%; height:2px; background:var(--border); transform:translateY(-50%);"></div>
      <div style="position:absolute; top:50%; left:${left}%; width:${width}%; height:8px; background:var(--ink-muted); transform:translateY(-50%); border-radius:4px;"></div>
      <div style="position:absolute; top:50%; left:${pos(t.threshold)}%; width:14px; height:14px; background:var(--accent); border:2px solid var(--bg-card); border-radius:50%; transform:translate(-50%,-50%); z-index:2;"></div>
    </div>
    <div style="display:flex; justify-content:space-between; font-size:11px; font-family:var(--mono); color:var(--ink-muted); margin:4px 0 16px;">
      <span>${fmt(lo, 0)}</span><span>${fmt(hi, 0)}</span>
    </div>
    ${kv('95% ДИ порога', `[${fmt(t.ci_low, 1)}; ${fmt(t.ci_high, 1)}]`)}
    ${kv('Свободный член (b0)', fmtCoef(t.intercept))}
    ${kv('Наклон (b1)', fmtCoef(t.slope))}
    ${kv('Респондентов в модели', t.n)}
    ${kv('Пересборок (успешных)', `${t.iterations} (${t.valid_iterations})`)}
  `;
}

// subsampling: {total, sizes:[{size, runs, skipped, p_min, p_max, p_mean, p_std_dev, significant_share}], too_large?}
function pRangeCell(row) {
  if (!row.runs) return '<span style="color:var(--ink-muted);">—</span>';
  const left = clamp(row.p_min, 0, 1) * 100;
  const width = Math.max(1, (clamp(row.p_max, 0, 1) - clamp(row.p_min, 0, 1)) * 100);
  return `
    <div style="position:relative; width:100%; min-width:140px; height:14px; background:var(--bg-panel); border-radius:7px; overflow:hidden;">
      <div style="position:absolute; top:4px; left:${left}%; width:${width}%; height:6px; background:var(--ink-muted); border-radius:3px;"></div>
      <div style="position:absolute; top:1px; left:${clamp(row.p_mean, 0, 1) * 100}%; width:3px; height:12px; background:var(--ink); transform:translateX(-50%);"></div>
      <div style="position:absolute; top:0; left:${ALPHA * 100}%; width:0; height:100%; border-left:1.5px dashed #f44336;"></div>
    </div>`;
}

function renderSubsampling(s) {
  const el = document.getElementById('subsamplingBlock');
  if (!el) return;
  if (!s) return emptyBlock('subsamplingBlock');

  const sizes = s.sizes || [];
  const tooLarge = s.too_large || [];

  const rows = sizes.map(r => `
    <tr>
      <td><strong>${r.size}</strong></td>
      <td>${r.runs}${r.skipped ? ` <span style="color:var(--ink-muted);">(пропущено ${r.skipped})</span>` : ''}</td>
      <td>${r.runs ? fmtP(r.p_min) : '—'}</td>
      <td>${r.runs ? `${fmt(r.p_mean, 4)} ± ${fmt(r.p_std_dev, 4)}` : '—'}</td>
      <td>${r.runs ? fmtP(r.p_max) : '—'}</td>
      <td style="width:100%;">${pRangeCell(r)}</td>
      <td>${r.runs ? fmtPct(r.significant_share) : '—'}</td>
    </tr>
  `).join('');

  el.innerHTML = `
    ${kv('Всего респондентов', s.total)}
    ${tooLarge.length ? kv('Не вычислялось (размер больше выборки)', tooLarge.join(', ')) : ''}
    <div class="sim-table-wrap" style="margin-top:16px;">
      <table class="sim-table">
        <thead>
          <tr>
            <th>Размер</th><th>Запусков</th><th>p min</th><th>p среднее ± σ</th><th>p max</th><th>Разброс p (0–1)</th><th>Значимых</th>
          </tr>
        </thead>
        <tbody>${rows || '<tr><td colspan="7" style="color:var(--ink-muted);">Нет данных</td></tr>'}</tbody>
      </table>
    </div>
    <div style="font-size:11px; color:var(--ink-muted); font-family:var(--mono); margin-top:8px;">
      серый отрезок — от p min до p max, чёрная метка — среднее, красная линия — порог 0.05
    </div>
  `;
}

// power: {groups:[{name,count,mean}], points:[{sample_size, runs, power}]}
function renderPower(p) {
  const el = document.getElementById('powerBlock');
  if (!el) return;
  if (!p) return emptyBlock('powerBlock');

  const groups = (p.groups || []).map(g => `
    <div style="font-size:12px; font-family:var(--mono); color:var(--ink-muted); padding:2px 0;">
      ${esc(g.name)}: n = ${g.count}, среднее ${fmt(g.mean, 1)}
    </div>`).join('');

  const points = (p.points || []).map(pt =>
    barRow(`n = ${pt.sample_size}`, `${pt.runs} запусков`, pt.power, fmtPct(pt.power, 1))
  ).join('');

  el.innerHTML = `
    <div style="margin-bottom:12px;">${groups}</div>
    ${points || '<div style="color:var(--ink-muted); font-size:13px;">Нет данных</div>'}
  `;
}

// sensitivity: {base_p, base_significant, overall_sd, levels:[{noise_share, noise_sd, runs, significant_share}]}
function renderSensitivity(s) {
  const el = document.getElementById('sensitivityBlock');
  if (!el) return;
  if (!s) return emptyBlock('sensitivityBlock');

  const levels = (s.levels || []).map(l =>
    barRow(`${fmt(l.noise_share * 100, 0)}% шума`, `σ = ${fmt(l.noise_sd, 2)} • ${l.runs} запусков`, l.significant_share, fmtPct(l.significant_share, 1))
  ).join('');

  el.innerHTML = `
    ${kv('Tukey p-value (без шума)', fmtP(s.base_p))}
    ${kv('Значимо без шума', s.base_significant ? 'да' : 'нет', s.base_significant ? 'var(--accent-2)' : undefined)}
    ${kv('σ всех баллов', fmt(s.overall_sd, 2))}
    <div style="margin-top:12px;">
      ${levels || '<div style="color:var(--ink-muted); font-size:13px;">Нет данных</div>'}
    </div>
  `;
}

// methods_compare: {methods:[{method, found, min_p, significant_count, total, key_pair_p, key_pair_found, note?}]}
function yesNo(flag) {
  return flag
    ? '<span style="color:var(--accent-2); font-weight:600;">✓ да</span>'
    : '<span style="color:var(--ink-muted); font-weight:600;">○ нет</span>';
}

function renderMethods(m) {
  const el = document.getElementById('methodsBlock');
  if (!el) return;
  if (!m || !(m.methods || []).length) return emptyBlock('methodsBlock');

  const rows = m.methods.map(r => `
    <tr>
      <td><strong>${esc(r.method)}</strong></td>
      <td>${yesNo(r.found)}</td>
      <td>${fmtP(r.min_p)}</td>
      <td>${r.significant_count} из ${r.total}</td>
      <td>${fmtP(r.key_pair_p)}</td>
      <td>${yesNo(r.key_pair_found)}</td>
      <td class="wrap">${r.note ? esc(r.note) : ''}</td>
    </tr>
  `).join('');

  el.innerHTML = `
    <div class="sim-table-wrap">
      <table class="sim-table">
        <thead>
          <tr>
            <th>Метод</th>
            <th>Различия найдены</th>
            <th>Мин. p</th>
            <th>Значимых пар</th>
            <th>p (Бюджетники − Платники)</th>
            <th>Значимо</th>
            <th>Примечание</th>
          </tr>
        </thead>
        <tbody>${rows}</tbody>
      </table>
    </div>
  `;
}

function renderExtended(d) {
  renderBootTukey(d.bootstrap_tukey);
  renderThreshold(d.threshold);
  renderSubsampling(d.subsampling);
  renderPower(d.power);
  renderSensitivity(d.sensitivity);
  renderMethods(d.methods_compare);
}

// ---------- Загрузка ----------

function setExtStatus(text) {
  const el = document.getElementById('extendedStatus');
  if (!el) return;
  el.style.display = text ? 'block' : 'none';
  el.innerText = text || '';
}

async function loadBase(errorDiv, resultsDiv) {
  const data = await apiRequest('/api/simulation');

  if (!data) {
    errorDiv.style.display = 'block';
    errorDiv.innerText = 'Не удалось получить данные с сервера. Проверьте, что бэкенд запущен.';
    return false;
  }
  if (data.message) {
    errorDiv.style.display = 'block';
    errorDiv.innerText = 'Недостаточно ответов для моделирования: нужно минимум по 2 респондента в группах «Бюджетники (8–10)» и «Платники (1–3)».';
    return false;
  }

  renderBase(data);
  resultsDiv.style.display = 'block';
  return true;
}

async function loadExtended(extResultsDiv) {
  setExtStatus('Считаем расширенные методы…');
  const data = await apiRequest('/api/simulation/extended');

  if (!data) {
    setExtStatus('Не удалось загрузить расширенные методы.');
    return false;
  }
  if (data.message) {
    setExtStatus('Недостаточно ответов для расширенных методов.');
    return false;
  }

  renderExtended(data);
  extResultsDiv.style.display = 'block';
  setExtStatus('');
  return true;
}

async function runSimulation() {
  const runBtn = document.getElementById('runSimBtn');
  const resultsDiv = document.getElementById('simulationResults');
  const extResultsDiv = document.getElementById('extendedResults');
  const statusBadge = document.getElementById('simStatus');
  const errorDiv = document.getElementById('simError');

  errorDiv.style.display = 'none';
  runBtn.disabled = true;
  runBtn.innerText = 'Считаем...';
  statusBadge.innerText = 'Выполняется';
  resultsDiv.style.display = 'none';
  extResultsDiv.style.display = 'none';

  // Оба запроса идут параллельно: базовые блоки появляются сразу, расширенные — когда посчитаются
  let results = [false, false];
  try {
    results = await Promise.all([
      loadBase(errorDiv, resultsDiv),
      loadExtended(extResultsDiv)
    ]);
  } catch (e) {
    console.error('Ошибка отрисовки моделирования:', e);
    errorDiv.style.display = 'block';
    errorDiv.innerText = 'Ошибка при отображении данных.';
  }

  runBtn.disabled = false;
  runBtn.innerText = 'Пересчитать';
  statusBadge.innerText = results.every(Boolean) ? 'Завершено' : 'Ошибка';
}

async function loadFooterCount() {
  const responses = await API.fetchResponses();
  const el = document.getElementById('footerCount');
  if (el && Array.isArray(responses)) el.innerText = `${responses.length} участников`;
}

document.addEventListener('DOMContentLoaded', () => {
  const runBtn = document.getElementById('runSimBtn');
  if (runBtn) runBtn.addEventListener('click', runSimulation);
  loadFooterCount();
  runSimulation();
});