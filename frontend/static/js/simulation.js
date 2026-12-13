const { escape: esc, number: fmt, pValue: fmtP } = UI;
const byId = id => document.getElementById(id);
const percent = value => Number.isFinite(value) ? fmt(value * 100) + '%' : '—';
const interval = (lo, hi) => `[${fmt(lo, 2)} – ${fmt(hi, 2)}]`;
const metric = (label, value) => `<div class="metric"><span>${label}</span><b>${value}</b></div>`;
const noSample = 'Нужно не менее двух анкет с баллами в каждой из групп 8–10 и 1–3.';
const noMethod = 'Недостаточно данных для расчёта.';
const outcome = text => `<p class="outcome">${text}</p>`;

function groupLabel(group) {
  if (/8\s*[-–]\s*10/.test(group.name)) return 'Высокая важность · 8–10';
  if (/4\s*[-–]\s*7/.test(group.name)) return 'Средняя важность · 4–7';
  if (/1\s*[-–]\s*3/.test(group.name)) return 'Низкая важность · 1–3';
  return esc(group.name);
}

function renderGroups(groups) {
  const count = groups.reduce((n, group) => n + group.count, 0);
  byId('footerCount').textContent = 'В расчёте · ' + count;
  byId('groupsContainer').innerHTML = groups.map(group => `
    <div class="stat-card">
      <div class="stat-value">${fmt(group.mean)}</div>
      <div class="stat-label">${groupLabel(group)}</div>
      <small>Анкет в группе · ${group.count}</small>
    </div>`).join('');
}

function bootstrapChart(b) {
  const limit = Math.max(1, Math.ceil(Math.max(Math.abs(b.ci_low), Math.abs(b.ci_high), Math.abs(b.diff)) * 1.1));
  const pos = n => 50 + n / limit * 50;
  return `<div class="sim-scale" aria-hidden="true">
    <div class="interval">
      <span style="left:${pos(b.ci_low)}%;width:${pos(b.ci_high) - pos(b.ci_low)}%"></span>
      <i style="left:${pos(b.diff)}%"></i>
    </div>
    <div class="scale-labels"><span>−${limit}</span><span>0</span><span>+${limit}</span></div>
  </div>` +
    metric('Разница средних, баллы', fmt(b.diff, 2)) +
    metric('95%-й интервал', interval(b.ci_low, b.ci_high)) +
    metric('Доля выборок с разницей выше нуля', percent(b.prob_positive));
}

function renderPValueHistogram(values) {
  byId('histogramPanel').hidden = !values?.length;
  if (!values?.length) return;
  const bins = Array(20).fill(0);
  for (const p of values) bins[Math.min(19, Math.floor(p * 20))]++;
  const max = Math.max(...bins, 1);
  const label = i => `${fmt(i / 20, 2)} – ${fmt((i + 1) / 20, 2)}`;
  byId('histCaption').textContent = `Число пересчётов по интервалам шириной 0,05. В первом интервале (p < 0,05) — ${bins[0]} из ${values.length}.`;
  byId('pValueHistogram').innerHTML = `
    <div class="histogram" aria-hidden="true">
      ${bins.map((n, i) => `<div title="${label(i)} · ${n}">${n || ''}<span style="height:${85 * n / max}%"></span></div>`).join('')}
    </div>
    <div class="scale-labels" aria-hidden="true"><span>0</span><span>0,25</span><span>0,5</span><span>0,75</span><span>1</span></div>
    <details class="histogram-data"><summary>Числа по интервалам</summary>
      <table><thead><tr><th>От, включительно</th><th>До</th><th>Число</th></tr></thead>
      <tbody>${bins.map((n, i) => `<tr><td>${fmt(i / 20, 2)}</td><td>${i === 19 ? '1 вкл.' : fmt((i + 1) / 20, 2)}</td><td>${n}</td></tr>`).join('')}</tbody></table>
    </details>`;
}

function renderBase(data) {
  const { groups, bootstrap: b, permutation: p, jackknife: j } = data;
  renderGroups(groups);
  const includesZero = b.ci_low <= 0 && b.ci_high >= 0;
  byId('bootstrapBlock').innerHTML = bootstrapChart(b) + outcome(includesZero
    ? 'Интервал включает ноль. Данные допускают отсутствие разницы.'
    : `Интервал исключает ноль. Выше средний балл в группе ${b.diff > 0 ? '8–10' : '1–3'}.`);
  byId('permutationBlock').innerHTML = p && p.available !== false
    ? metric('Исходная F-статистика', fmt(p.f_value, 4)) + metric('Перестановочное p', fmtP(p.p_value)) +
      outcome(p.significant ? 'Обнаружено различие средних как минимум у двух групп.'
        : 'Статистически значимых различий не выявлено.')
    : esc(p?.reason || noMethod);
  const usable = j && j.available !== false && j.total > 0;
  byId('jackknifeBlock').innerHTML = usable
    ? `<div class="jackknife"><div>
        ${metric('Исходная разница', fmt(j.base_diff, 2))}
        ${metric('Исходное p', fmtP(j.base_p))}
        ${metric('Значимых пересчётов', j.significant_count + ' из ' + j.total + ' · ' + percent(j.significant_count / j.total))}
      </div><div>
        ${metric('Минимальное p', fmtP(j.p_min))}
        ${metric('Максимальное p', fmtP(j.p_max))}
        ${metric('Среднее p ± σ', fmt(j.p_mean, 4) + ' ± ' + fmt(j.p_std_dev, 4))}
      </div></div>` + outcome(j.robust ? 'Исключение отдельной анкеты не меняет вывод.' : 'Вывод зависит от отдельных анкет.')
    : esc(j?.reason || noMethod);
  renderPValueHistogram(usable ? j.p_values : null);
}

function renderThreshold(t) {
  if (!t) return 'По этим данным модель не определяет границу.';
  const outside = t.threshold < 0 || t.threshold > 300;
  const wide = t.valid_iterations > 0 && (t.ci_low < 0 || t.ci_high > 300);
  return metric('Оценка, баллы ЦТ и ЦЭ', fmt(t.threshold)) +
    metric('95%-й интервал', t.valid_iterations ? interval(t.ci_low, t.ci_high) : '—') +
    metric('Свободный член и наклон', fmt(t.intercept, 4) + ' / ' + fmt(t.slope, 5)) +
    metric('Анкет в модели', t.n) + metric('Успешных повторов', t.valid_iterations + ' из ' + t.iterations) +
    (outside ? outcome('Граница за пределами шкалы 0–300. Модель не даёт применимого порога.')
      : wide ? outcome('Интервал выходит за шкалу 0–300. Оценка границы неточна.') : '');
}

function renderSubsampling(s) {
  if (!s) return noMethod;
  const rows = (s.sizes || []).map(r => `<tr>
    <td>${r.size}</td><td>${r.runs}</td><td>${r.skipped}</td>
    <td>${r.runs ? fmtP(r.p_min) : '—'}</td>
    <td>${r.runs ? fmt(r.p_mean, 4) + ' ± ' + fmt(r.p_std_dev, 4) : '—'}</td>
    <td>${r.runs ? fmtP(r.p_max) : '—'}</td>
    <td>${r.runs ? percent(r.significant_share) : '—'}</td>
  </tr>`).join('');
  return metric('Всего анкет', s.total) +
    (s.too_large?.length ? metric('Размеры больше выборки', esc(s.too_large.join(', '))) : '') +
    (rows ? `<div class="sim-table-wrap" tabindex="0" role="region" aria-label="Результаты подвыборок"><table class="sim-table">
      <thead><tr><th>Анкет</th><th>Запусков</th><th>Пропущено</th><th>Мин. p</th>
      <th>Среднее p ± σ</th><th>Макс. p</th><th>Значимых</th></tr></thead>
      <tbody>${rows}</tbody></table></div>` : '');
}

function barRow(label, sub, value) {
  return `<div class="power-row">
    <span>${label}<small>${sub}</small></span>
    <div class="track" aria-hidden="true"><div style="width:${value * 100}%"></div></div>
    <b>${percent(value)}</b>
  </div>`;
}

function renderMethods(data) {
  if (!data?.methods?.length) return noMethod;
  const rows = data.methods.map(r => {
    const overall = r.method === 'ANOVA';
    const pair = !overall && r.key_pair_available !== false;
    return `<tr>
      <th scope="row">${esc(r.method)}</th>
      <td>${fmtP(r.min_p)}</td>
      <td>${overall ? '—' : r.significant_count + ' из ' + r.total}</td>
      <td>${pair ? fmtP(r.key_pair_p) : '—'}</td>
      <td>${!pair ? '—' : r.key_pair_found ? 'Да' : 'Нет'}</td>
      <td class="wrap">${esc(r.note || '—')}</td>
    </tr>`;
  }).join('');
  return `<div class="sim-table-wrap" tabindex="0" role="region" aria-label="Сравнение методов"><table class="sim-table"><thead><tr>
    <th>Метод</th><th>Мин. p</th><th>Значимых пар</th><th>p для 8–10 и 1–3</th>
    <th>Пара значима</th><th>Примечание</th>
  </tr></thead><tbody>${rows}</tbody></table></div>`;
}

function renderExtended(data) {
  const { bootstrap_tukey: b, power, sensitivity: s } = data;
  byId('bootTukeyBlock').innerHTML = b ? bootstrapChart(b) +
    metric('Исходное p по Тьюки', fmtP(b.tukey_p)) + metric('Повторов', b.iterations) : noMethod;
  byId('thresholdBlock').innerHTML = renderThreshold(data.threshold);
  byId('subsamplingBlock').innerHTML = renderSubsampling(data.subsampling);
  byId('powerBlock').innerHTML = power?.points?.map(pt =>
    barRow('n = ' + pt.sample_size, pt.runs + ' запусков', pt.power)).join('') || noMethod;
  byId('sensitivityBlock').innerHTML = s ? metric('Исходное p по Тьюки', fmtP(s.base_p)) +
    metric('Стандартное отклонение баллов', fmt(s.overall_sd, 2)) +
    (s.levels || []).map(row => barRow(percent(row.noise_share) + ' шума',
      `σ = ${fmt(row.noise_sd, 2)} · ${row.runs} запусков`, row.significant_share)).join('') : noMethod;
  byId('methodsBlock').innerHTML = renderMethods(data.methods_compare);
}

async function loadSimulation(extended) {
  const status = byId(extended ? 'extendedStatus' : 'simError');
  try {
    const data = await API.request('/api/simulation' + (extended ? '/extended' : ''));
    if (data.message || data.available === false) {
      status.textContent = extended && data.message ? '' : (data.reason || noSample);
      return 'empty';
    }
    if (Number.isFinite(data.seed)) {
      byId('seedInfo').textContent = `Начальное значение генератора · ${data.seed}. На неизменной выборке расчёт воспроизводим.`;
    }
    if (extended) renderExtended(data);
    else renderBase(data);
    byId(extended ? 'extendedResults' : 'simulationResults').hidden = false;
    status.textContent = '';
    return 'ok';
  } catch {
    status.textContent = 'Не удалось получить ' + (extended ? 'дополнительные' : 'основные') + ' расчёты. Повторите попытку.';
    return 'error';
  }
}

async function runSimulation() {
  const button = byId('runSimBtn');
  const status = byId('simStatus');
  button.disabled = true;
  status.textContent = 'Выполняется';
  for (const id of ['simError', 'seedInfo', 'footerCount', 'extendedStatus']) byId(id).textContent = '';
  for (const id of ['simulationResults', 'extendedResults']) byId(id).hidden = true;
  try {
    await API.config();
    byId('extendedStatus').textContent = 'Считаем дополнительные показатели…';
    const states = await Promise.all([loadSimulation(false), loadSimulation(true)]);
    status.textContent = states.every(v => v === 'ok') ? 'Завершено' : states.includes('ok')
      ? 'Часть результатов' : states.includes('error') ? 'Ошибка' : 'Мало данных';
  } catch {
    byId('simError').textContent = 'Не удалось загрузить настройки моделирования. Повторите попытку.';
    status.textContent = 'Ошибка';
  } finally {
    button.disabled = false;
  }
}

byId('runSimBtn').addEventListener('click', runSimulation);
runSimulation();
