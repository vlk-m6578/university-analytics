// Bind to a Google Form. Configure an installable form-submit trigger.
// Set API_ORIGIN and WEBHOOK_SECRET in script properties. Never log response tokens.
function onUniversityFormSubmit(event) {
  const properties = PropertiesService.getScriptProperties();
  const origin = (properties.getProperty('API_ORIGIN') || '').replace(/\/+$/, '');
  const secret = properties.getProperty('WEBHOOK_SECRET');
  if (!secret || !/^https:\/\/[^/]+$/.test(origin)) throw new Error('Проверьте свойства проекта');
  const response = event.response;
  const answers = {};
  const allowed = new Set([
    'Ваш возраст?', 'Ваш пол?', 'В каком городе Вы живёте?',
    'Введите сумму баллов ЦТ и ЦЭ (0-300):', 'Введите средний балл аттестата:',
    'Насколько для Вас важно поступление на бюджетную форму обучения?',
    'Насколько для Вас важно наличие общежития?',
    'Насколько для Вас важна близость ВУЗа к дому?',
    'Какой язык программирования Вам ближе?', 'С чем Вы уже знакомы?',
    'Кем Вы работаете или стажируетесь?', 'Какой самый большой проект Вы уже делали?',
    'С чем Вам интереснее работать?', 'Какую задачу Вы бы выбрали?',
    'Какой формат обучения Вам подходит?',
    'Какие льготы или индивидуальные достижения у вас есть?',
    'Какое IT-направление вас интересует?'
  ]);
  for (const item of response.getItemResponses()) {
    const title = item.getItem().getTitle().trim();
    if (allowed.has(title)) answers[title] = item.getResponse();
  }
  const request = {
    method: 'post',
    contentType: 'application/json',
    headers: { 'X-Webhook-Secret': secret },
    followRedirects: false,
    muteHttpExceptions: true,
    payload: JSON.stringify({
      eventId: response.getId(),
      timestamp: response.getTimestamp().toISOString(),
      answers: answers
    })
  };
  const result = UrlFetchApp.fetch(origin + '/api/form-webhook', request);
  if (result.getResponseCode() !== 200) throw new Error('HTTP ' + result.getResponseCode());
  return JSON.parse(result.getContentText()).response_token;
}
