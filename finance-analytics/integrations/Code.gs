/** @OnlyCurrentDoc */
const FINANCE = Object.freeze({
  txHeaders: ['amount', 'category', 'description', 'date', 'status', 'id', 'message'],
  budgetHeaders: ['category', 'limit', 'status', 'message'],
  keys: {url: 'FINANCE_URL', token: 'FINANCE_TOKEN', expires: 'FINANCE_EXPIRES'}
});

function onOpen() {
  SpreadsheetApp.getUi().createMenu('Finance Analytics')
    .addItem('1. Подготовить листы', 'prepareFinanceSheets')
    .addItem('2. Войти / зарегистрироваться', 'showFinanceLogin')
    .addSeparator()
    .addItem('Отправить выбранную транзакцию', 'sendSelectedTransaction')
    .addItem('Отправить выбранный бюджет', 'sendSelectedBudget')
    .addItem('Обновить отчёт', 'refreshFinanceReport')
    .addSeparator()
    .addItem('Выйти', 'logoutFinance').addToUi();
}

function runFinanceUi_(action) {
  try { action(); }
  catch (error) { SpreadsheetApp.getUi().alert(String(error.message || 'Ошибка операции')); }
}

function withFinanceLock_(action) {
  const lock = LockService.getDocumentLock();
  if (!lock || !lock.tryLock(1000)) throw new Error('В таблице уже выполняется операция. Дождитесь завершения.');
  try { return action(); }
  finally { lock.releaseLock(); }
}

function financeSheet_(name) {
  const sheet = SpreadsheetApp.getActiveSpreadsheet().getSheetByName(name);
  if (!sheet) throw new Error('Нет листа ' + name + '. Выполните «Подготовить листы».');
  return sheet;
}

function checkFinanceHeaders_(sheet, headers) {
  const actual = sheet.getRange(1, 1, 1, headers.length).getDisplayValues()[0];
  if (actual.some((value, i) => value !== headers[i])) {
    throw new Error('Заголовки листа ' + sheet.getName() + ' отличаются от ожидаемых. Данные не изменены.');
  }
}

function prepareFinanceSheets() {
  runFinanceUi_(() => withFinanceLock_(() => {
    const ss = SpreadsheetApp.getActiveSpreadsheet();
    [['Transactions', FINANCE.txHeaders], ['Budgets', FINANCE.budgetHeaders]].forEach(item => {
      let sheet = ss.getSheetByName(item[0]);
      if (!sheet) {
        sheet = ss.insertSheet(item[0]);
        sheet.getRange(1, 1, 1, item[1].length).setValues([item[1]]);
      } else {
        checkFinanceHeaders_(sheet, item[1]);
      }
      sheet.setFrozenRows(1);
      sheet.getRange(1, 1, 1, item[1].length).setFontWeight('bold');
      sheet.autoResizeColumns(1, item[1].length);
    });
    let report = ss.getSheetByName('Report');
    if (!report) {
      report = ss.insertSheet('Report');
      report.getRange('A1:A4').setValues([['from'], ['to'], ['total'], ['updated / status']]);
      const now = new Date();
      const zone = ss.getSpreadsheetTimeZone();
      const today = Utilities.formatDate(now, zone, 'yyyy-MM-dd');
      report.getRange('B1:B2').setNumberFormat('@').setValues([[today.slice(0, 8) + '01'], [today]]);
      report.getRange('A5:E5').setValues([['category', 'amount', 'budget', 'remaining', 'budgetUsedPercent']]);
      report.setFrozenRows(5);
      report.getRange('B3').setNumberFormat('0.00');
      report.getRange('B6:E' + report.getMaxRows()).setNumberFormat('0.00');
      report.autoResizeColumns(1, 5);
    } else {
      const labels = report.getRange('A1:A4').getDisplayValues().map(row => row[0]);
      if (labels.join('|') !== 'from|to|total|updated / status') {
        throw new Error('Существующий Report имеет другую структуру. Не перезаписываю его.');
      }
    }
    ss.toast('Листы готовы. Заполняйте данные начиная со строки 2.', 'Finance Analytics', 6);
  }));
}

function showFinanceLogin() {
  runFinanceUi_(() => {
    const template = HtmlService.createTemplateFromFile('Login');
    template.baseUrl = PropertiesService.getUserProperties().getProperty(FINANCE.keys.url) || '';
    SpreadsheetApp.getUi().showModalDialog(template.evaluate().setWidth(450).setHeight(510), 'Вход в Finance Analytics');
  });
}

function normalizedFinanceUrl_(value) {
  const url = String(value || '').trim().replace(/\/+$/, '');
  if (!/^https:\/\/[a-zA-Z0-9.-]+(?::[0-9]+)?$/.test(url)) {
    throw new Error('Нужен публичный HTTPS-адрес Gateway без пути, например https://finance.example.com');
  }
  if (/^https:\/\/(localhost|127(?:\.\d{1,3}){3}|0\.0\.0\.0|[^/]*\.local)(?::|$)/i.test(url)) {
    throw new Error('Локальный адрес не подходит для Apps Script.');
  }
  return url;
}

function financeHttp_(url, method, payload, token) {
  const options = {
    method: method.toLowerCase(),
    headers: {Accept: 'application/json'},
    muteHttpExceptions: true,
    followRedirects: false,
    validateHttpsCertificates: true
  };

  // Специальный заголовок только для бесплатных доменов ngrok.
  if (/^https:\/\/[a-z0-9-]+\.ngrok-free\.(dev|app)(?::443)?(?:\/|$)/i.test(url)) {
    options.headers['ngrok-skip-browser-warning'] = '1';
  }

  if (token) options.headers.Authorization = 'Bearer ' + token;

  if (payload !== undefined) {
    options.contentType = 'application/json; charset=utf-8';
    options.payload = JSON.stringify(payload);
  }

  let response;
  try {
    response = UrlFetchApp.fetch(url, options);
  } catch (_) {
    throw new Error('Не получен ответ API. Для операции записи результат неизвестен: проверьте данные на сервере перед повтором.');
  }

  const status = response.getResponseCode();
  let data;
  try {
    data = JSON.parse(response.getContentText());
  } catch (_) {
    const error = new Error('HTTP ' + status + ': API вернул не JSON. Проверьте адрес Gateway и промежуточный прокси.');
    // Даже 2xx с неверным телом может означать успешную запись.
    error.httpStatus = status;
    throw error;
  }

  if (status < 200 || status >= 300) {
    const message = data && typeof data.error === 'string'
      ? data.error.slice(0, 300)
      : 'ошибка API';
    const error = new Error('HTTP ' + status + ': ' + message);
    error.httpStatus = status;
    throw error;
  }

  return {status: status, data: data};
}

function loginFinanceFromDialog(form) {
  const lock = LockService.getUserLock();
  if (!lock.tryLock(1000)) throw new Error('Вход уже выполняется.');
  try {
    const url = normalizedFinanceUrl_(form.baseUrl);
    const username = String(form.username || '').trim();
    const password = String(form.password || '');
    if (!username || !password) throw new Error('Введите имя пользователя и пароль.');
    const credentials = {username: username, password: password};
    if (form.registerFirst === true) {
      const registered = financeHttp_(url + '/api/auth/register', 'post', credentials);
      if (registered.status !== 201) throw new Error('Неожиданный ответ регистрации. Проверьте пользователя перед повтором.');
    }
    const response = financeHttp_(url + '/api/auth/login', 'post', credentials);
    const data = response.data;
    const expiry = data && Date.parse(data.expires_at);
    if (response.status !== 200 || !data || typeof data.token !== 'string' || !data.token ||
        data.token_type !== 'Bearer' || !Number.isFinite(expiry) || expiry <= Date.now()) {
      throw new Error('Неожиданный формат ответа входа.');
    }
    PropertiesService.getUserProperties().setProperties({
      [FINANCE.keys.url]: url,
      [FINANCE.keys.token]: data.token,
      [FINANCE.keys.expires]: data.expires_at
    });
    return 'Вход выполнен. JWT действует до ' + data.expires_at;
  } finally { lock.releaseLock(); }
}

function financeSession_() {
  const props = PropertiesService.getUserProperties();
  const url = normalizedFinanceUrl_(props.getProperty(FINANCE.keys.url));
  const token = props.getProperty(FINANCE.keys.token);
  const expiry = Date.parse(props.getProperty(FINANCE.keys.expires) || '');
  if (!token || !Number.isFinite(expiry) || expiry <= Date.now() + 5000) {
    throw new Error('Войдите через меню Finance Analytics. JWT отсутствует или истёк.');
  }
  return {url: url, token: token};
}

function logoutFinance() {
  runFinanceUi_(() => {
    const props = PropertiesService.getUserProperties();
    props.deleteProperty(FINANCE.keys.token);
    props.deleteProperty(FINANCE.keys.expires);
    SpreadsheetApp.getActiveSpreadsheet().toast('JWT удалён из настроек текущего пользователя.', 'Finance Analytics', 5);
  });
}

function positiveFinanceNumber_(value, field) {
  const text = String(value).trim();
  if (!/^\d+(?:[.,]\d+)?$/.test(text)) throw new Error(field + ': введите положительное число без разделителей тысяч.');
  const number = Number(text.replace(',', '.'));
  if (!Number.isFinite(number) || number <= 0) throw new Error(field + ': требуется положительное конечное число.');
  return number;
}

function financeDate_(value) {
  let text;
  if (value instanceof Date && !isNaN(value.getTime())) {
    text = Utilities.formatDate(value, SpreadsheetApp.getActiveSpreadsheet().getSpreadsheetTimeZone(), 'yyyy-MM-dd');
  } else { text = String(value || '').trim(); }
  if (!/^\d{4}-\d{2}-\d{2}$/.test(text)) throw new Error('Дата должна иметь формат YYYY-MM-DD.');
  const date = new Date(text + 'T00:00:00Z');
  if (isNaN(date.getTime()) || date.toISOString().slice(0, 10) !== text) throw new Error('Некорректная календарная дата.');
  return text;
}

function financeCell_(value) {
  if (value === undefined || value === null) return '';
  if (typeof value === 'string' && /^\s*[=+@-]/.test(value)) return "'" + value;
  return value;
}

function sendSelectedTransaction() { runFinanceUi_(() => withFinanceLock_(() => sendFinanceRow_('Transactions'))); }
function sendSelectedBudget() { runFinanceUi_(() => withFinanceLock_(() => sendFinanceRow_('Budgets'))); }

function sendFinanceRow_(name) {
  const ss = SpreadsheetApp.getActiveSpreadsheet();
  const sheet = ss.getActiveSheet();
  const range = ss.getActiveRange();
  if (sheet.getName() !== name || !range || range.getNumRows() !== 1 || range.getRow() < 2) {
    throw new Error('Выберите одну строку данных на листе ' + name + '.');
  }
  const isTx = name === 'Transactions';
  const headers = isTx ? FINANCE.txHeaders : FINANCE.budgetHeaders;
  checkFinanceHeaders_(sheet, headers);
  const row = range.getRow();
  const values = sheet.getRange(row, 1, 1, headers.length).getValues()[0];
  const statusCol = isTx ? 5 : 3;
  if (String(values[statusCol - 1]).trim()) {
    throw new Error('У строки уже есть статус. Автоматический повтор запрещён. Сначала проверьте результат предыдущей отправки.');
  }
  const session = financeSession_();
  const category = String(values[isTx ? 1 : 0] || '').trim();
  if (!category) throw new Error('Категория не должна быть пустой.');
  const payload = isTx ? {
    amount: positiveFinanceNumber_(values[0], 'amount'),
    category: category,
    description: String(values[2] || ''),
    date: financeDate_(values[3])
  } : {category: category, limit: positiveFinanceNumber_(values[1], 'limit')};
  const resultRange = sheet.getRange(row, statusCol, 1, isTx ? 3 : 2);
  resultRange.setValues([isTx ? ['SENDING', '', 'Ожидание API'] : ['SENDING', 'Ожидание API']]);
  SpreadsheetApp.flush();
  try {
    const response = financeHttp_(session.url + (isTx ? '/api/transactions' : '/api/budgets'), 'post', payload, session.token);
    const data = response.data;
    if (response.status !== 201 || !data || data.category !== category ||
        (isTx && (!Number.isInteger(data.id) || data.id <= 0))) {
      throw new Error('Неожиданный ответ записи. Проверьте данные на сервере перед повтором.');
    }
    resultRange.setValues([isTx ? ['SENT', data.id, 'HTTP 201'] : ['SENT', 'HTTP 201']]);
    ss.toast('Данные записаны: HTTP 201.', 'Finance Analytics', 5);
  } catch (error) {
    const noWrite = [400, 401, 403, 404, 405, 409, 413, 415, 422].indexOf(error.httpStatus) >= 0;
    const state = noWrite ? 'REJECTED' : 'UNKNOWN';
    const message = financeCell_(String(error.message || 'Ошибка отправки').slice(0, 500));
    resultRange.setValues([isTx ? [state, '', message] : [state, message]]);
    throw error;
  }
}

function refreshFinanceReport() {
  runFinanceUi_(() => withFinanceLock_(() => {
    const sheet = financeSheet_('Report');
    try {
      const session = financeSession_();
      const dates = sheet.getRange('B1:B2').getValues();
      const from = financeDate_(dates[0][0]);
      const to = financeDate_(dates[1][0]);
      if (from > to) throw new Error('from должен быть не позже to.');
      const response = financeHttp_(session.url + '/api/reports/summary?from=' + encodeURIComponent(from) + '&to=' + encodeURIComponent(to), 'get', undefined, session.token);
      const data = response.data;
      if (response.status !== 200 || !data || typeof data.total !== 'number' || !Number.isFinite(data.total) || data.from !== from || data.to !== to) {
        throw new Error('Неожиданный формат отчёта.');
      }
      const categories = data.categories == null ? [] : data.categories;
      if (!Array.isArray(categories)) throw new Error('categories должен быть массивом.');
      const rows = categories.map(item => {
        if (!item || typeof item.category !== 'string' || typeof item.amount !== 'number' || !Number.isFinite(item.amount)) {
          throw new Error('Некорректная строка отчёта.');
        }
        const optional = ['budget', 'remaining', 'budgetUsedPercent'].map(key => {
          if (item[key] == null) return '';
          if (typeof item[key] !== 'number' || !Number.isFinite(item[key])) throw new Error('Некорректное поле отчёта: ' + key);
          return item[key];
        });
        return [financeCell_(item.category), item.amount].concat(optional);
      });
      const required = Math.max(6, rows.length + 5);
      if (sheet.getMaxRows() < required) sheet.insertRowsAfter(sheet.getMaxRows(), required - sheet.getMaxRows());
      sheet.getRange(6, 1, sheet.getMaxRows() - 5, 5).clearContent();
      if (rows.length) sheet.getRange(6, 1, rows.length, 5).setValues(rows);
      sheet.getRange('B3').setValue(data.total);
      sheet.getRange('B4').setValue('OK: ' + Utilities.formatDate(new Date(), SpreadsheetApp.getActiveSpreadsheet().getSpreadsheetTimeZone(), 'yyyy-MM-dd HH:mm:ss'));
      sheet.getRange(6, 2, sheet.getMaxRows() - 5, 4).setNumberFormat('0.00');
    } catch (error) {
      sheet.getRange('B4').setValue(financeCell_('ERROR — старый отчёт не обновлён: ' + String(error.message).slice(0, 300)));
      throw error;
    }
  }));
}
