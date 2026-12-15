const { escape: esc, number: fmt } = UI;
const byId = id => document.getElementById(id);
const profile = byId('profileForm');
const fields = profile.elements;
const checkboxes = [...profile.querySelectorAll('input[type="checkbox"]')];
const examples = new Map();
const formats = { fulltime: 'дневная', parttime: 'заочная', distance: 'дистанционная' };
const funding = { budget: 'Бюджет', paid: 'Платное обучение', benefit: 'Возможна льгота по медали' };
let activeRequest;
let report;
let config;

function invalidateResults() {
  activeRequest?.abort();
  activeRequest = null;
  report = null;
  byId('resultsSection').hidden = true;
  byId('recommendationsGrid').replaceChildren();
  byId('userInfo').textContent = '';
  byId('warnings').textContent = '';
  byId('pickStatus').textContent = '';
  byId('exportStatus').textContent = '';
}

function updateProfile() {
  const valid = [fields.avg_score, fields.avg_grade].every(field => field.validity.valid);
  byId('scorePreview').textContent = valid
    ? fmt(fields.avg_score.valueAsNumber + fields.avg_grade.valueAsNumber * 10) : '-';
  for (const range of profile.querySelectorAll('input[type="range"]')) {
    range.nextElementSibling.textContent = range.value;
  }
  const count = checkboxes.filter(input => input.checked).length;
  byId('benefitCount').textContent = count ? '· ' + count : '';
}

function useExample(row) {
  const answer = label => String(row[label] ?? '').trim();
  fields.avg_score.value = answer('Введите сумму баллов ЦТ и ЦЭ (0-300):');
  fields.avg_grade.value = answer('Введите средний балл аттестата:').replace(',', '.');
  fields.direction.value = answer('Какое IT-направление вас интересует?');
  fields.city.value = answer('В каком городе Вы живёте?');
  const format = answer('Какой формат обучения Вам подходит?');
  fields.study_format.value = {
    'Очный (дневной)': 'fulltime', 'Заочный': 'parttime', 'Дистанционный': 'distance'
  }[format] || format;
  fields.budget_importance.value = answer('Насколько для Вас важно поступление на бюджетную форму обучения?');
  fields.dormitory_importance.value = answer('Насколько для Вас важно наличие общежития?');
  fields.distance_importance.value = answer('Насколько для Вас важна близость ВУЗа к дому?');
  const benefits = answer('Какие льготы или индивидуальные достижения у вас есть?').toLowerCase();
  fields.gold_medal.checked = benefits.includes('золотая медаль');
  fields.silver_medal.checked = benefits.includes('серебряная медаль');
  fields.republican_olympiad.checked = benefits.includes('республиканской олимпиады');
  fields.regional_olympiad.checked = benefits.includes('областной олимпиады');
  fields.first_sports_rank.checked = benefits.includes('спортивные разряды');
  fields.university_diploma.checked = benefits.includes('университетской олимпиады');
  updateProfile();
}

function collectProfile() {
  return {
    avg_score: fields.avg_score.valueAsNumber,
    avg_grade: fields.avg_grade.valueAsNumber,
    city: fields.city.value.trim(),
    direction: fields.direction.value,
    study_format: fields.study_format.value,
    budget_importance: fields.budget_importance.valueAsNumber,
    dormitory_importance: fields.dormitory_importance.valueAsNumber,
    distance_importance: fields.distance_importance.valueAsNumber,
    benefits: Object.fromEntries(checkboxes.map(input => [input.name, input.checked]))
  };
}

function distance(rec) {
  return Number.isFinite(rec.distance_km) ? `${fmt(rec.distance_km)} км` : 'расстояние неизвестно';
}

function thresholds(rec) {
  const text = value => value > 0 ? fmt(value, 0) : 'нет данных';
  return `Бюджет · ${text(rec.pass_score_budget)} / Платное · ${text(rec.pass_score_paid)}`;
}

function withHistory(rec, total) {
  const hasForecast = rec.in_catalog && Number.isFinite(rec.latest_budget);
  let history = '';
  let difference = '';
  if (Number.isFinite(rec.latest_budget)) {
    history = `Проходной на бюджет в ${rec.latest_year} году - ${fmt(rec.latest_budget, 0)}.`;
    if (rec.pass_score_budget > 0 && rec.latest_budget !== rec.pass_score_budget) {
      difference = 'Проходной отличается от справочного порога, по которому выполнен подбор.';
      if (total < rec.latest_budget) difference += ' Ваш балл ниже опубликованного.';
    }
  }
  return { ...rec, history, difference, hasForecast };
}

function card(rec, index) {
  const id = Number(rec.specialty_id);
  const uni = rec.university_name;
  const images = Object.hasOwn(UNIVERSITY_IMAGES, uni) ? UNIVERSITY_IMAGES[uni] : UNIVERSITY_IMAGES.default;
  const site = Object.hasOwn(UNIVERSITY_LINKS, uni) ? UNIVERSITY_LINKS[uni] : null;
  const title = esc(rec.specialty_name);
  const position = index % images.length;
  return `<article class="uni-card">
    <div class="campus">
      <img src="${esc(images[position])}" alt="" loading="lazy">
      ${images.length > 1 ? `<button data-index="${index}" aria-label="Следующее фото вуза ${esc(uni)}">${position + 1} / ${images.length} →</button>` : ''}
    </div>
    <div>
      <p class="institution">${esc(uni)} · ${esc(rec.university_city)}</p>
      <h3>${title}</h3>
    </div>
    <div>
      <strong>${esc(funding[rec.funding])}</strong> · ${esc(formats[rec.study_format])}<br>
      ${esc(rec.direction)} · ${distance(rec)} · ${rec.has_dormitory ? 'есть общежитие' : 'без общежития'}
    </div>
    <div class="score-line">
      <small>Справочник без указания года</small>
      <p>${thresholds(rec)}</p>
      ${rec.history ? `<p class="year-score">${esc(rec.history)}</p>` : ''}
      ${rec.difference ? `<p class="score-warning">${esc(rec.difference)}</p>` : ''}
    </div>
    ${rec.reasons?.length ? `<ul>${rec.reasons.map(reason => `<li>${esc(reason)}</li>`).join('')}</ul>` : ''}
    <div class="action-row">
      ${rec.in_catalog ? `<a href="catalog.html?id=${id}" aria-label="Карточка в каталоге, ${title}, ${esc(uni)}">${rec.history ? 'История баллов' : 'В каталог'} →</a>` : ''}
      ${rec.hasForecast ? `<a href="forecast.html?id=${id}" aria-label="Прогноз, ${title}, ${esc(uni)}">Прогноз</a>` : ''}
      ${site ? `<a href="${esc(site)}" target="_blank" rel="noopener noreferrer">Сайт вуза ↗</a>` : ''}
    </div>
  </article>`;
}

function showResults(result, source) {
  if (!Array.isArray(result.recommendations)) throw new Error('Нет списка рекомендаций');
  const list = result.recommendations.map(rec => withHistory(rec, result.total_score));
  const messages = [...(result.warnings || [])];
  const warnings = messages.join(' ');
  if (list.length === 0) {
    byId('pickStatus').textContent = `${warnings || 'Подходящих вариантов нет.'} Измените форму обучения или приоритеты.`;
    byId('pickStatus').focus();
    return;
  }
  const info = `${source} · ${fmt(result.total_score)} из 400. В карточках приведены пороги из каталога в баллах. Итог зачисления зависит от конкурса.`;
  byId('userInfo').textContent = info;
  byId('warnings').textContent = warnings;
  byId('warnings').hidden = !warnings;
  const grid = byId('recommendationsGrid');
  grid.innerHTML = list.map(card).join('');
  for (const button of grid.querySelectorAll('.campus button')) {
    const images = UNIVERSITY_IMAGES[list[button.dataset.index].university_name];
    let position = Number(button.dataset.index) % images.length;
    button.addEventListener('click', () => {
      position = (position + 1) % images.length;
      const image = button.previousElementSibling;
      image.src = images[position];
      button.textContent = `${position + 1} / ${images.length} →`;
    });
  }
  const lines = [
    'ВУЗ-Аналитика · Рекомендации', new Date().toLocaleDateString('ru-RU'),
    config.demo ? 'Демонстрационный режим' : '', info, warnings,
    ...list.map((rec, i) => [
      `\n${i + 1}. ${rec.university_name} · ${rec.university_city} · ${distance(rec)}`,
      rec.specialty_name, `${rec.direction} · ${formats[rec.study_format]} · ${funding[rec.funding]}`,
      'Справочник без указания года. ' + thresholds(rec), rec.history, rec.difference, ...(rec.reasons || [])
    ].filter(Boolean).join('\n'))
  ];
  report = new File([lines.filter(Boolean).join('\n')], 'recommendations.txt', { type: 'text/plain;charset=utf-8' });
  byId('shareResultsBtn').hidden = !(navigator.share && navigator.canShare?.({ files: [report] }));
  byId('resultsSection').hidden = false;
  byId('resultTitle').textContent = `Подходящие варианты · ${list.length}`;
  byId('resultTitle').focus();
  byId('resultsSection').scrollIntoView({ block: 'start' });
}

async function searchRecommendations(payload, source) {
  invalidateResults();
  const controller = new AbortController();
  activeRequest = controller;
  const status = byId('pickStatus');
  status.textContent = 'Подбираем специальности…';
  try {
    const result = await API.postRecommendations(payload, controller.signal);
    if (activeRequest !== controller) return;
    status.textContent = '';
    showResults(result, source);
  } catch (error) {
    if (activeRequest !== controller) return;
    const message = error.status === 400 && error.body?.error;
    status.textContent = message || (payload.response_token && [401, 403, 404].includes(error.status)
      ? 'Код анкеты не найден. Проверьте код и повторите запрос.'
      : 'Не удалось получить рекомендации. Повторите подбор.');
    status.focus();
  }
}

function downloadReport() {
  if (!report) return;
  const link = document.createElement('a');
  link.href = URL.createObjectURL(report);
  link.download = report.name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}

async function shareRecommendations() {
  const file = report;
  if (!file) return;
  try {
    await navigator.share({ title: 'ВУЗ-Аналитика · Рекомендации', files: [file] });
  } catch (error) {
    if (report === file && error.name !== 'AbortError') {
      byId('exportStatus').textContent = 'Не удалось поделиться. Скачайте текстовый файл.';
    }
  }
}

async function loadExamples() {
  const hint = byId('demoHint');
  byId('demoForm').hidden = false;
  try {
    const rows = await API.fetchResponses();
    for (const row of rows || []) {
      if (/^[1-9]\d*$/.test(row._id)) examples.set(String(row._id), row);
    }
    if (!examples.size) {
      hint.textContent = 'Примеров пока нет. Заполните форму вручную.';
      return;
    }
    const ids = [...examples.keys()];
    byId('exampleIds').replaceChildren(...ids.map(id => new Option(id, id)));
    byId('userIdInput').value = examples.has('2') ? '2' : ids[0];
    byId('searchBtn').disabled = false;
    hint.textContent = `Выберите одну из синтетических анкет (${ids.length}) или заполните форму ниже.`;
  } catch {
    hint.textContent = 'Примеры недоступны. Можно заполнить форму вручную.';
  }
}

async function initialize() {
  byId('retryConfig').hidden = true;
  try {
    config = await API.config();
    if (config.cities?.length) byId('cities').replaceChildren(...config.cities.map(city => new Option(city, city)));
    byId('configStatus').hidden = true;
    byId('picker').hidden = false;
    if (config.demo) loadExamples();
  } catch {
    byId('configStatus').textContent = 'Не удалось загрузить настройки подбора.';
    byId('retryConfig').hidden = false;
  }
}

byId('demoForm').addEventListener('submit', event => {
  event.preventDefault();
  invalidateResults();
  const id = byId('userIdInput').value;
  const row = examples.get(id);
  if (!row) {
    byId('pickStatus').textContent = 'Анкета не найдена. Выберите ID из списка.';
    byId('pickStatus').focus();
    return;
  }
  useExample(row);
  if (profile.reportValidity()) searchRecommendations(collectProfile(), 'Синтетическая анкета №' + id);
});
byId('tokenForm').addEventListener('submit', event => {
  event.preventDefault();
  const field = byId('responseToken');
  const token = field.value.trim();
  field.value = '';
  searchRecommendations({ response_token: token }, 'По коду анкеты');
});
profile.addEventListener('submit', event => {
  event.preventDefault();
  searchRecommendations(collectProfile(), 'Ручной подбор');
});
profile.addEventListener('reset', () => {
  invalidateResults();
  byId('responseToken').value = '';
  byId('userIdInput').value = '';
  requestAnimationFrame(updateProfile);
});
byId('picker').addEventListener('input', () => {
  invalidateResults();
  updateProfile();
});
byId('saveResultsBtn').addEventListener('click', downloadReport);
byId('shareResultsBtn').addEventListener('click', shareRecommendations);
byId('retryConfig').addEventListener('click', initialize);
initialize();
