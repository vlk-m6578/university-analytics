const { escape: esc, number: fmt, pValue: fmtP } = UI;
const byId = id => document.getElementById(id);
const none = 'Недостаточно данных';
const colors = ['var(--accent-2)', 'var(--accent)', 'var(--accent-warm)', 'var(--ink-muted)', 'var(--ink-faint)'];

function renderDistribution(id, rows, total, aliases) {
  const values = (rows || []).filter(r => r.count > 0);
  const known = values.reduce((n, r) => n + r.count, 0);
  if (!known) {
    byId(id).textContent = 'Нет ответов';
    return;
  }
  if (known < total) values.push({ name: 'Без ответа', count: total - known });
  let angle = 0;
  const segments = [];
  const legend = values.map(({ name, count }, i) => {
    const color = colors[i % colors.length];
    const share = count / total * 100;
    segments.push(`${color} ${angle}% ${angle + share}%`);
    angle += share;
    const label = Object.hasOwn(aliases, name) ? aliases[name] : name;
    return `<li><span class="legend-dot" style="background:${color}"></span>
      <span>${esc(label)} · ${count}</span><b>${fmt(share)}%</b></li>`;
  }).join('');
  byId(id).innerHTML = `<div class="pie" aria-hidden="true" style="background:conic-gradient(${segments.join(',')})">
    <strong>${total}</strong></div><ul class="legend">${legend}</ul>`;
}

function renderLanguagesChart(rows) {
  const sorted = [...(rows || [])].sort((a, b) => b.count - a.count);
  const max = sorted[0]?.count || 1;
  byId('languagesChart').innerHTML = sorted.map(row => `
    <div class="language-row"><span>${esc(row.name)}</span><b>${row.count}</b>
      <div class="track" aria-hidden="true"><div style="width:${100 * row.count / max}%"></div></div>
    </div>`).join('') || 'Нет ответов';
}

function renderSummary(summary, factors) {
  byId('totalRespondents').textContent = summary.count;
  byId('footerCount').textContent = `Анкет в выборке · ${summary.count}`;
  byId('meanAge').textContent = fmt(summary.mean_age);
  byId('avgScore').textContent = fmt(summary.mean_score);
  byId('topPriority').textContent = factors.filter(f => f.average === factors[0].average)
    .map(f => f.factor_name).join(', ') || '-';
  const date = byId('lastUpdateDate');
  const timestamp = Date.parse(summary.updated_at);
  date.hidden = !Number.isFinite(timestamp);
  if (!date.hidden) date.textContent = 'Последняя анкета · ' + new Date(timestamp).toLocaleDateString('ru-RU');
  renderDistribution('genderChart', summary.gender, summary.count, { Женский: 'Женщины', Мужской: 'Мужчины' });
  renderDistribution('formatChart', summary.formats, summary.count, {
    'Очный (дневной)': 'Очная', 'Заочный': 'Заочная', 'Дистанционный': 'Дистанционная',
    fulltime: 'Очная', parttime: 'Заочная', distance: 'Дистанционная'
  });
  renderLanguagesChart(summary.languages);
  byId('topFactorsList').innerHTML = factors.map((f, index) => `
    <div class="factor-row">
      <span class="factor-index">${index + 1}</span>
      <span>${esc(f.factor_name)} <small>n = ${f.count}</small></span>
      <div class="track" aria-hidden="true"><div style="width:${f.average * 10}%"></div></div>
      <strong>${fmt(f.average, 2)}</strong>
    </div>`).join('') || none;
}

function renderConfidenceIntervals(rows) {
  const lo = Math.min(1, ...rows.map(r => r.lower));
  const hi = Math.max(10, ...rows.map(r => r.upper));
  const pos = n => 100 * (n - lo) / (hi - lo);
  byId('ciChartContainer').innerHTML = rows.map(r => `
    <div class="ci-row">
      <div>${esc(r.factor_name)} <small>n = ${r.count}</small></div>
      <div class="interval" aria-hidden="true">
        <span style="left:${pos(r.lower)}%; width:${pos(r.upper) - pos(r.lower)}%"></span>
        <i style="left:${pos(r.mean)}%"></i>
      </div>
      <div><b>${fmt(r.mean, 2)}</b> [${fmt(r.lower, 2)} – ${fmt(r.upper, 2)}]</div>
    </div>`).join('') || none;
}

function significance(test) {
  return test.significant ? '<strong class="significant">Значимо</strong>' : 'Не значимо';
}

function renderTests(stats) {
  const rows = [
    ['Бюджет', 'F', stats.anova_budget],
    ['Близость к дому', 'F', stats.anova_distance],
    ['Общежитие', 'F', stats.anova_dormitory],
    ['ИТ-направление', 'H', stats.kruskal_wallis]
  ].map(([label, symbol, test]) => {
    const cells = test && test.available !== false
      ? `<td>${symbol} = ${fmt(test.f_value ?? test.h_value, 3)}</td><td>${fmtP(test.p_value)}</td><td>${significance(test)}</td>`
      : `<td colspan="3">${esc(test?.reason || none)}</td>`;
    return `<tr><th scope="row">${label}</th>${cells}</tr>`;
  });
  byId('anovaTable').innerHTML = `<table>
    <thead><tr><th>Фактор</th><th>Статистика</th><th>p</th><th>Вывод</th></tr></thead>
    <tbody>${rows.join('')}</tbody></table>`;

  const sp = stats.spearman;
  byId('correlationList').innerHTML = sp && sp.available !== false
    ? `<div class="test-values"><b>ρ = ${fmt(sp.rho, 3)}</b><span>p = ${fmtP(sp.p_value)}</span>
      <span>n = ${sp.count}</span><span>${significance(sp)}</span></div>`
    : esc(sp?.reason || none);

  const test = stats.tukey;
  const table = byId('tukeyTableContainer');
  if (!test?.pairs?.length || test.available === false) {
    table.textContent = test?.reason || none;
    return;
  }
  const group = name => `${esc(name)} · ${fmt(test.group_means?.[name])}`;
  table.innerHTML = `<table>
    <thead><tr><th>Группа 1 · среднее</th><th>Группа 2 · среднее</th><th>Разница</th><th>p</th><th>Вывод</th></tr></thead>
    <tbody>${test.pairs.map(pair => `<tr>
      <td>${group(pair.group1)}</td><td>${group(pair.group2)}</td><td>${fmt(Math.abs(pair.mean_diff), 2)}</td>
      <td>${fmtP(pair.p_value)}</td><td>${significance(pair)}</td>
      </tr>`).join('')}</tbody></table>`;
}

async function loadDashboard() {
  const status = byId('dashboardStatus');
  const retry = byId('retryStats');
  retry.hidden = true;
  status.textContent = 'Загружаем статистику…';
  try {
    const [, stats] = await Promise.all([API.config(), API.fetchStatistics()]);
    if (stats.summary?.count === 0 || stats.message === 'no data yet') {
      status.textContent = 'Пока нет анкет. После заполнения опроса обновите страницу.';
      retry.hidden = false;
      return;
    }
    if (!Number.isInteger(stats.summary?.count)) throw new Error('Нет сводки');
    renderSummary(stats.summary, stats.ranking?.factors || []);
    renderTests(stats);
    renderConfidenceIntervals(stats.confidence_intervals?.intervals || []);
    status.hidden = true;
    byId('dashboard').hidden = false;
  } catch {
    status.textContent = 'Не удалось загрузить статистику. Попробуйте ещё раз.';
    retry.hidden = false;
  }
}

byId('retryStats').addEventListener('click', loadDashboard);
loadDashboard();
