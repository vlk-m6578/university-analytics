'use strict';
const $ = id => document.getElementById(id);
const { escape: esc, number: fmt } = UI;
const years = [2023, 2024, 2025, 2026];
const isForecast = document.body.dataset.page === 'forecast';
const score = n => Number.isFinite(n) ? fmt(n, Number.isInteger(n) ? 0 : 1) : '—';
const signed = n => (n >= .05 ? '+' : '') + score(n);
const byYear = (item, year) => item.results.find(r => r.year === year);
const option = (v, name) => '<option value="' + esc(v) + '">' + esc(name) + '</option>';
const unique = list => [...new Set(list.map(s => s.university_id))];
const programLabel = s => [s.university, s.name, '#' + s.id].join(' · ');
const fromLink = Number(new URLSearchParams(location.search).get('id'));
let chosen = fromLink || 163;
let catalog = [], predictions = [], universities = [], paid = false;
let activeRequest, groupRequest;
const selectID = id => {
  chosen = id;
  const url = new URL(location.href);
  url.searchParams.set('id', id);
  history.replaceState(null, '', url);
};
function notice(text = '', retry) {
  $('message').textContent = text;
  if (retry) {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'secondary-btn';
    button.textContent = 'Повторить';
    button.onclick = retry;
    $('message').append(' ', button);
  }
}
function universityOptions() {
  $('university').innerHTML = option('', 'Все три вуза') + universities.map(u => option(u.id, u.name)).join('');
}

// A tie is displayed as a hollow diamond. It never replaces a full threshold
// in a connected line, a trend calculation, an error or the prediction input.
function plot(dates, series, interval) {
  const traces = series.map(s => ({
    ...s,
    values: dates.map((_, i) => s.points[i] ?? s.ties?.[i]),
    isTie: i => s.points[i] == null && s.ties?.[i] != null,
  }));
  const values = traces.flatMap(s => s.values).concat(interval || []).filter(Number.isFinite);
  if (!values.length) return '<p class="explanation">Опубликованных порогов за эти годы нет. Подробности в источниках.</p>';
  const lower = Math.max(0, Math.floor((Math.min(...values) - 6) / 10) * 10);
  const upper = Math.min(400, Math.ceil((Math.max(...values) + 6) / 10) * 10);
  const x = i => 60 + i * 380 / (dates.length - 1);
  const y = n => 179 - (n - lower) / (upper - lower) * 148;
  const grid = [0, .5, 1].map(t => {
    const n = lower + (upper - lower)*t;
    return `<path d="M43 ${y(n)}H468"/><text x="20" y="${y(n)+4}">${n}</text>`;
  }).join('');
  let body = dates.map((d,i) => `<text x="${x(i)}" y="221">${d}</text>`).join('');
  if (interval) {
    body += `<rect x="${x(dates.length-1)-12}" y="${y(interval[1])}" width="24" height="${y(interval[0])-y(interval[1])}" rx="7" fill="var(--accent)" opacity=".13"/>`;
  }
  const descriptions = [];
  let hasTie = false;
  for (const trace of traces) {
    const { points, values, label, color, isTie } = trace;
    values.forEach((v, i) => {
      if (!Number.isFinite(v)) return;
      const tie = isTie(i);
      hasTie ||= tie;
      if (Number.isFinite(points[i-1]) && !tie) {
        body += `<path d="M${x(i-1)} ${y(points[i-1])}L${x(i)} ${y(v)}" stroke="${color}" stroke-width="2.6"/>`;
      }
      const close = traces.every(t => Number.isFinite(t.values[i])) && Math.abs(y(traces[0].values[i])-y(traces[1].values[i])) < 36;
      const bottom = traces[0].values[i] <= traces[1].values[i] ? traces[0] : traces[1];
      const offset = close && trace === bottom ? 21 : -11;
      const desc = `${dates[i]} · ${label} · ${score(v)}${tie ? ' (полупроходной)' : ''}`;
      descriptions.push(desc);
      const marker = tie
        ? `<path class="tie-marker" d="M0 -7L7 0L0 7L-7 0Z" fill="var(--bg-card)" stroke="${color}" stroke-width="2.2"/>`
        : `<circle r="5.4" fill="${color}" stroke="var(--bg-card)" stroke-width="1.5"/>`;
      body += `<g transform="translate(${x(i)},${y(v)})"><title>${esc(desc)}</title>${marker}
        <text class="point" y="${offset}" fill="${color}">${score(v)}${tie?'*':''}</text></g>`;
    });
  }
  return `<div class="timeline"><svg viewBox="0 0 485 235" role="img" aria-label="${esc(descriptions.join('. '))}">
    <g class="grid">${grid}</g>${body}</svg>
    <div class="key">${series.map(s => `<span style="color:${s.color}">${s.label}</span>`).join('')}
    ${hasTie ? '<span class="tie">Полупроходной*</span>' : ''}</div></div>`;
}
function sourceLink(url, name) {
  if (!/^https?:\/\//i.test(url)) return '';
  return `<a rel="noopener noreferrer" target="_blank" href="${esc(url)}">${esc(name || 'Источник')} ↗</a>`;
}
function sourceNote(text) {
  return (text || '').split(/(https?:\/\/[^\s]+)/i).map((part,i) =>
    i % 2 ? sourceLink(part, 'Дополнительный источник') : esc(part)
  ).join('');
}
function catalogDetail(s) {
  if (!s) {
    $('detail').innerHTML = '<p>По этим фильтрам специальностей нет. Измените запрос или сбросьте фильтры.</p>';
    return;
  }
  const rows = years.map(year => byYear(s,year));
  const graph = plot(years, [
    {label:'Бюджет', color:'var(--accent-2)', points:rows.map(r => r?.pass_score), ties:rows.map(r => r?.partial_score)},
    {label:'Платное', color:'var(--accent)', points:rows.map(r => r?.paid_score), ties:rows.map(r => r?.paid_partial_score)},
  ]);
  const facts = s.history;
  const delta = facts.length >= 2 ? facts.at(-1).score - facts[0].score : null;
  const sources = s.results.map(r => `<li><strong>${r.year}</strong><div>
    ${sourceLink(r.source_url, r.source_name)} ${sourceNote(r.note)}
    ${r.partial_score != null ? ' Полупроходной — '+score(r.partial_score)+'.' : ''}
    ${r.paid_url ? '<br>'+sourceLink(r.paid_url, 'Платное · ' + (r.paid_name || 'Источник'))+' '+sourceNote(r.paid_note) : ''}
    ${r.paid_partial_score != null ? ' Полупроходной на платное — '+score(r.paid_partial_score)+'.' : ''}
    </div></li>`).join('');
  $('detail').innerHTML = `<h2>${esc(s.university)} · ${esc(s.name)}</h2>
    <div class="duo">${graph}<div class="facts">
      <div class="kicker">${esc(s.direction)} · № ${s.id}</div>
      ${delta != null ? `<strong class="big">${signed(delta)}</strong><p>Изменение бюджетного порога в баллах с ${facts[0].year} по ${facts.at(-1).year} год</p>` : '<p>Для сравнения нужно хотя бы два года с проходным на бюджет.</p>'}
      <p class="muted">Справочник без года · бюджет ${score(s.catalog_budget)}, платное ${score(s.catalog_paid)}</p>
      ${facts.length ? `<a class="btn" href="forecast.html?id=${s.id}">Посмотреть прогноз →</a>` : ''}
    </div></div>
    ${sources ? `<details><summary>Источники и оговорки по годам</summary><ul class="sources">${sources}</ul></details>` : ''}
    `;
}
function filterCatalog() {
  const query = $('search').value.toLowerCase().trim();
  const id = /^#?\d+$/.test(query) ? Number(query.replace('#','')) : null;
  const matches = catalog.filter(s =>
    (!$('university').value || s.university_id === Number($('university').value)) &&
    (id!=null ? s.id===id : programLabel(s).toLowerCase().includes(query))
  );
  const field = paid ? 'paid_score' : 'pass_score';
  const partialField = paid ? 'paid_partial_score' : 'partial_score';
  const results = matches.flatMap(s => s.results);
  const full = results.filter(r => r[field] != null).length;
  const tied = results.filter(r => r[field] == null && r[partialField] != null).length;
  const current = matches.find(s => s.id === chosen) || matches[0];
  $('coverage').textContent = `Специальностей — ${matches.length} из ${catalog.length}. Проходных — ${full}, только полупроходных — ${tied}. Звёздочкой отмечен полупроходной балл. Чем темнее ячейка, тем выше балл.`;
  $('matrix').innerHTML = matches.map(s => {
    const cells = years.map(year => {
      const r = byYear(s,year);
      const n = r?.[field], partial = r?.[partialField];
      const note = paid ? r?.paid_note : r?.note;
      if (n == null && partial != null) {
        return `<td class="tie-score" title="Полупроходной балл. Зачислена только часть абитуриентов" aria-label="Полупроходной балл ${score(partial)}">${score(partial)}*</td>`;
      }
      if (n == null) return `<td title="${esc(note || 'Нет подтверждённого проходного')}">—</td>`;
      const bg = n ? ` style="background:rgba(43,96,84,${Math.max(.05,(n-100)/1000)})"` : '';
      return `<td${bg}>${score(n)}${partial ? `<small title="Полупроходной балл"> ${partial}*</small>` : ''}</td>`;
    }).join('');
    return `<tr class="${s === current ? 'selected' : ''}"><th scope="row"><button type="button" data-id="${s.id}" aria-pressed="${s===current}">
      <small>${esc(s.university)} · № ${s.id}</small>${esc(s.name)}</button></th>${cells}<td>${score(paid?s.catalog_paid:s.catalog_budget)}</td></tr>`;
  }).join('');
  catalogDetail(current);
}
function initCatalog() {
  $('period').textContent = '2023 — 2026';
  $('footerCount').textContent = `Вузов — ${universities.length || unique(catalog).length} · Специальностей — ${catalog.length}`;
  $('search').oninput = $('university').onchange = filterCatalog;
  $('reset').onclick = () => {
    $('university').value = $('search').value = '';
    $('budget').click();
  };
  for (const tab of ['paid','budget']) $(tab).onclick = () => {
    paid = tab === 'paid';
    $('budget').setAttribute('aria-pressed',!paid);
    $('paid').setAttribute('aria-pressed',paid);
    filterCatalog();
  };
  $('matrix').onclick = e => {
    const btn = e.target.closest('button[data-id]');
    if (!btn) return;
    selectID(Number(btn.dataset.id));
    filterCatalog();
    $('detail').tabIndex = -1;
    $('detail').focus({preventScroll:true});
    $('detail').scrollIntoView({block:'start'});
  };
  filterCatalog();
  if (fromLink && !catalog.some(s=>s.id===fromLink)) notice('Этой специальности нет в дневном каталоге трёх вузов. Показана первая из списка.');
}

function forecastDetail() {
  const s = catalog.find(s => s.id === chosen), p = predictions.find(p=>p.id === chosen);
  if (!s || !p) {
    $('detail').innerHTML = '<p>Нет проходных до выбранного года. Выберите более поздний год или другой вуз.</p>';
    return;
  }
  const year = Number($('year').value);
  const dates = Array.from({length:year-2022}, (_,i)=>2023+i);
  const {pass_score:actual, partial_score:tie} = byYear(s,year) || {};
  const graph = plot(dates, [
    {label:'Факт',color:'var(--accent-2)',points:dates.map(d=>byYear(s,d)?.pass_score), ties:dates.map(d=>byYear(s,d)?.partial_score)},
    {label:'Прогноз',color:'var(--accent)',points:dates.map(d=>d===year?p.predicted:null)}
  ],[p.low,p.high]);
  const rt = p.used_rt ? `РТ-1 и РТ-2${p.synthetic_rt?' (синтетические)':''} — ${score(s.rt1)} и ${score(s.rt2)}. Среднее — ${fmt(p.rt_average,2)}. Вес среднего — ${$('weight').value}%.` :
    Number($('weight').value) === 0 ? 'РТ отключены.' : 'Нет пары РТ за этот год. Расчёт только по истории.';
  $('detail').innerHTML = `<h2>${esc(s.university)} · ${esc(s.name)}</h2>
    <div class="duo">${graph}<div class="facts">
      <div class="kicker">Прогноз на ${year} год</div>
      <strong class="big">${fmt(p.predicted)}</strong>
      <p>80% сценариев от ${score(p.low)} до ${score(p.high)} баллов</p>
      <p>${actual!=null ? `Факт — <b>${score(actual)}</b> · Ошибка — ${signed(p.predicted-actual)}` : tie!=null ? `Известен полупроходной балл — <b>${score(tie)}*</b>` : 'Проходной за этот год неизвестен.'}</p>
      <a href="catalog.html?id=${chosen}">История и источники ↗</a>
    </div></div>
    <p class="model-text">До ${year} года учтено наблюдений — ${p.years_used}, последнее в ${p.last_year} году. Базовый прогноз — ${fmt(p.baseline)}. ${rt}
    ${s.results.some(r=>r.partial_score!=null && r.year<=year) ? 'Полупроходные баллы отмечены отдельно и не входят в расчёт.' : ''}
    ${p.years_used===1?'<b>Одно наблюдение даёт лишь приблизительный ориентир.</b>':''}</p>
    <details><summary>Как получен прогноз</summary>
      <p>Для простого среднего все годы равнозначны. В исходной модели наблюдения получают веса 1, 2, 3 и далее по порядку. Начиная с трёх точек к среднему прибавляется половина линейного тренда с поправкой на расстояние до выбранного года. В третьем варианте берём последний известный балл.</p>
      <p>При наличии двух РТ берём среднее двух этапов с заданным весом, оставшуюся часть даёт исторический прогноз. Результат ограничен 400 баллами. Интервал на графике показывает разброс сценариев. Точность проверяем отдельно по истории без РТ.</p>
    </details>`;
}
function programOptions() {
  const available = predictions.filter(p => !$('university').value || p.university_id === Number($('university').value))
    .sort((a,b)=>programLabel(a).localeCompare(programLabel(b),'ru'));
  const selected = available.find(p=>p.id===chosen) || available[0];
  $('program').innerHTML = available.map(s => option(s.id, programLabel(s))).join('');
  if (selected) {
    chosen = selected.id;
    $('program').value = chosen;
  }
  $('program').disabled = !available.length;
  forecastDetail();
}
const methods = [['model','С трендом'],['plain_mean','Среднее'],['naive_last_year','Последний балл']];
function backtest(result) {
  $('checkNote').textContent = 'Для каждого года берём только предыдущие наблюдения. Сравнение без РТ. Чем меньше средняя абсолютная ошибка (MAE), тем точнее прогноз.';
  if (!result.overall) {
    $('errors').textContent = 'Нет пар «прогноз и факт» для этой выборки.';
    return;
  }
  const rows = [...result.years,result.overall];
  const max = Math.max(1,...rows.flatMap(r=>methods.map(([key])=>r[key].mae)));
  const head = `<thead><tr><th>Год</th><th>Пар</th>${methods.map(([,label])=>`<th>${label}</th>`).join('')}</tr></thead>`;
  const body = rows.map(r => {
    const best = Math.min(...methods.map(([key])=>r[key].mae));
    return `<tr><th>${r.year||'Все'}</th><td>${r.model.n}</td>${methods.map(([key])=>`<td><div class="error-bar ${r[key].mae===best?'best':''}">
       <span style="width:${r[key].mae/max*100}%"></span><b>${fmt(r[key].mae)}</b></div></td>`).join('')}</tr>`;
  }).join('');
  const metrics = methods.map(([key,label])=>{
    const row=result.overall[key];
    return `<tr><th>${label}</th><td>${fmt(row.rmse)}</td><td>${signed(row.bias)}</td><td>${fmt(row.within_10)}%</td></tr>`;
  }).join('');
  $('errors').innerHTML = `<h3>Средняя ошибка в баллах</h3>
    <div class="table-scroll"><table class="error-grid">${head}<tbody>${body}</tbody></table></div>
    <p class="muted">Зелёным отмечена наименьшая ошибка в каждой строке. Последняя строка учитывает все доступные пары по выбранному вузу или всем вузам.</p>
    <details><summary>Другие показатели точности</summary>
      <div class="table-scroll"><table><thead><tr><th>Метод</th><th>RMSE</th><th>Смещение</th><th>В пределах ±10</th></tr></thead><tbody>${metrics}</tbody></table></div>
      <p>RMSE сильнее учитывает крупные ошибки. Положительное смещение означает завышенный прогноз. Последний столбец показывает долю прогнозов с ошибкой до десяти баллов включительно.</p>
    </details>`;
}
function outcomeTable(list) {
  return `<div class="table-scroll"><table class="outcomes"><thead><tr><th>Выборка</th><th>Участники</th><th>Достигли порога</th><th>Монте-Карло</th></tr></thead>
  <tbody>${list.map(r=>`<tr><th scope="row">${r.specialty_id ? `<a href="catalog.html?id=${r.specialty_id}">${esc(r.university)} · ${esc(r.name)}</a>`:esc(r.name)}</th>
    <td>${r.recommended}</td><td>${r.direct_passed} · ${fmt(r.direct_share)}%</td><td>${fmt(r.expected_passed)} · ${fmt(r.pass_rate)}%</td></tr>`).join('')}</tbody></table></div>`;
}
function renderGroup(data) {
  const f=data.forecast;
  const total=`Анкет с дневной формой — ${data.total}. Без подходящих вариантов — ${data.no_matches}, без прогноза по ним — ${data.missing_threshold}, с некорректными данными — ${data.invalid}. Эти группы исключены из расчёта.`;
  if (!f) {
    $('cohort').innerHTML = `<div class="page-status">Не хватает анкет для расчёта. ${total}</div>`;
    return;
  }
  const top=Math.max(...f.score_counts,1);
  const hist=f.score_counts.map((n,i)=>`<div class="language-row"><span>${i*50}–${i===7?400:'&lt;'+(i+1)*50}</span><b>${n}</b>
    <div class="track"><div style="width:${n*100/top}%"></div></div></div>`).join('');
  $('cohort').innerHTML = `<div class="stats-row">
      <section class="stats-block"><h3>Набирают порог</h3>
        <div class="pie" style="background:conic-gradient(var(--accent-2) ${f.direct_share}%,var(--bg-panel) 0)"><strong>${fmt(f.direct_share)}%</strong></div>
        <p class="centered">${f.direct_passed} из ${f.students} участников</p>
        <p class="model-text">Монте-Карло · <b>${fmt(f.share)}%</b> в среднем (${fmt(f.expected_passed)} чел.). В 80% сценариев от ${f.low} до ${f.high} человек.</p>
      </section>
      <section class="stats-block"><h3>Сумма баллов участников</h3>${hist}</section>
    </div>
    <p class="explanation">${total} Изменение баллов сохраняет исходный список рекомендаций.</p>
    <section class="stats-block"><h3>По вузам</h3>${outcomeTable(f.by_university)}
      <p class="muted">Один человек может учитываться в нескольких вузах. Складывать строки нельзя.</p>
      <details><summary>Показать по специальностям (${f.by_specialty.length})</summary>${outcomeTable(f.by_specialty)}</details>
    </section>`;
}
function query() {
  const params=new URLSearchParams({year:$('year').value, method:$('method').value, rt_weight:Number($('weight').value)/100});
  if ($('university').value) params.set('university_id',$('university').value);
  return params;
}
async function loadGroup() {
  groupRequest?.abort();
  groupRequest=new AbortController();
  const params=query();
  params.set('scope',$('scope').value);
  params.set('delta',$('delta').value);
  $('cohort').textContent='Считаем 2 000 сценариев…';
  try {
    renderGroup(await API.request('/api/prediction/cohort?'+params,null,groupRequest.signal));
  } catch(e) {
    if (e.name!=='AbortError') {
      $('cohort').innerHTML = '<button type="button" class="secondary-btn">Повторить расчёт</button>';
      $('cohort').prepend(e.message+' ');
      $('cohort').querySelector('button').onclick=loadGroup;
    }
  }
}
async function loadForecast(initial=false) {
  activeRequest?.abort();
  groupRequest?.abort();
  activeRequest = new AbortController();
  const {signal} = activeRequest;
  const params=query();
  const year=Number($('year').value);
  $('period').textContent = year===2027 ? '2027 · прогноз' : year+' · проверка';
  $('weight').disabled = !catalog.some(s=>s.rt_year===year && s.rt1!=null && s.rt2!=null);
  $('weightLabel').textContent=$('weight').disabled?'нет пары РТ':$('weight').value+'%';
  notice('Пересчитываем…');
  for(const id of ['detail','errors','cohort']) $(id).textContent='';
  try {
    const all=new URLSearchParams(params);
    all.delete('university_id');
    const [pred,test] = await Promise.all(['pass-score?'+all,'backtest?'+params].map(path=>API.request('/api/prediction/'+path,null,signal)));
    if (signal.aborted) return;
    predictions=pred.predictions;
    $('footerCount').textContent = `Прогнозов — ${predictions.length} · Вузов — ${unique(predictions).length}`;
    const missing=initial && fromLink && !predictions.some(s=>s.id===fromLink);
    programOptions();
    backtest(test);
    notice(missing?'На этот год для выбранной специальности нет прогноза. Показана другая программа.':'');
    $('view').hidden = false;
    await loadGroup();
  } catch (e) {
    if (!signal.aborted) notice(e.message,()=>loadForecast());
  }
}
async function start() {
  try {
    const [cfg, data]=await Promise.all([API.config(), API.request('/api/catalog')]);
    catalog=data.specialties;
    universities=data.universities || [];
    universityOptions();
    if (!isForecast) {
      notice();
      initCatalog();
      $('view').hidden=false;
      return;
    }
    const original=catalog.find(s=>s.id===fromLink);
    $('year').value=original?.history[0]?.year===cfg.default_year ? cfg.default_year+1 : cfg.default_year;
    $('program').onchange=()=>{selectID(Number($('program').value));forecastDetail();};
    for (const id of ['university','year','method','weight']) $(id).onchange=()=>loadForecast();
    $('weight').oninput=()=>{$('weightLabel').textContent=$('weight').value+'%';};
    $('delta').oninput=()=>{$('deltaLabel').textContent=signed(Number($('delta').value));};
    $('scope').onchange=$('delta').onchange=loadGroup;
    await loadForecast(true);
  } catch(e) {notice(e.message,start);}
}
start();
