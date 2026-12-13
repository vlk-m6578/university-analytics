// Все страницы работают с тем же сервером, который отдаёт HTML.
async function apiRequest(endpoint, data = null, signal) {
  const options = { method: 'GET', headers: { Accept: 'application/json' }, signal, cache: 'no-store' };
  if (data !== null) {
    options.method = 'POST';
    options.headers['Content-Type'] = 'application/json';
    options.body = JSON.stringify(data);
  }
  const response = await fetch(endpoint, options);
  const body = await response.json().catch(() => null);
  if (!response.ok || body === null) {
    const error = new Error(body?.error || 'Не удалось получить данные сервера');
    error.status = response.status;
    error.body = body;
    throw error;
  }
  return body;
}

let configRequest;
function loadConfig() {
  if (!configRequest) {
    configRequest = apiRequest('/api/config').then(config => {
      if (typeof config.demo !== 'boolean') throw new Error('Неизвестный режим данных');
      const note = document.getElementById('demoNote');
      if (note) {
        const labels = [];
        if (config.demo) labels.push('Демонстрационный режим. Анкеты сгенерированы для примера.');
        if (config.synthetic_rt) labels.push('Для 2026 года доступны синтетические РТ-1 и РТ-2.');
        note.textContent = labels.join(' ');
        note.hidden = labels.length === 0;
      }
      return config;
    }).catch(error => {
      configRequest = null;
      throw error;
    });
  }
  return configRequest;
}

window.API = {
  request: apiRequest,
  config: loadConfig,
  fetchStatistics: () => apiRequest('/api/stats'),
  fetchResponses: () => apiRequest('/api/responses'),
  postRecommendations: (data, signal) => apiRequest('/api/recommend', data, signal)
};

// Числа и подписи в графиках и таблицах выводим одинаково на всех страницах.
window.UI = {
  escape: value => String(value ?? '').replace(/[&<>"']/g, c => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;'
  })[c]),
  number: (value, digits = 1) => Number.isFinite(value)
    ? value.toLocaleString('ru-RU', { minimumFractionDigits: digits, maximumFractionDigits: digits })
    : '—',
  pValue: value => Number.isFinite(value) && value < 0.001 ? '&lt; 0,001' : UI.number(value, 4)
};
