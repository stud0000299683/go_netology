/**
 * Меню «Финансы» для Google Таблицы.
 * Скрипт ходит в HTTP API Gateway и передаёт JWT.
 *
 * Перед первым запуском: Проект → Настройки проекта → Свойства скрипта,
 * ключ API_URL, значение — публичный адрес Gateway без слэша в конце.
 *
 * Лист «Транзакции»: A дата, B сумма, C категория, D описание, E статус.
 * Лист «Бюджеты»: A категория, B лимит, C статус.
 * Лист «Импорт»: вставленный CSV, первая строка — заголовок.
 * Лист «Отчёт» заполняет пункт меню.
 */

var SHEET_TX = 'Транзакции';
var SHEET_BUDGET = 'Бюджеты';
var SHEET_IMPORT = 'Импорт';
var SHEET_REPORT = 'Отчёт';

function onOpen() {
  SpreadsheetApp.getUi()
    .createMenu('Финансы')
    .addItem('Подготовить листы', 'prepareSheets')
    .addItem('Регистрация', 'registerUser')
    .addItem('Войти', 'loginUser')
    .addSeparator()
    .addItem('Отправить транзакции', 'pushTransactions')
    .addItem('Отправить бюджеты', 'pushBudgets')
    .addItem('Загрузить CSV с листа «Импорт»', 'importCsvSheet')
    .addSeparator()
    .addItem('Загрузить отчёт', 'pullReport')
    .addItem('Выгрузить траты на лист', 'pullTransactions')
    .addToUi();
}

function prepareSheets() {
  var book = SpreadsheetApp.getActive();
  ensureSheet(book, SHEET_TX, ['Дата', 'Сумма', 'Категория', 'Описание', 'Статус']);
  ensureSheet(book, SHEET_BUDGET, ['Категория', 'Лимит', 'Статус']);
  ensureSheet(book, SHEET_IMPORT, ['Вставьте CSV начиная с этой строки, включая заголовок']);
  ensureSheet(book, SHEET_REPORT, ['Категория', 'Потрачено', 'Лимит', 'Процент']);
}

function registerUser() {
  var creds = askCredentials('Регистрация');
  if (!creds) {
    return;
  }
  var res = callApi('/api/auth/register', 'post', JSON.stringify(creds), 'application/json');
  saveToken(res);
}

function loginUser() {
  var creds = askCredentials('Вход');
  if (!creds) {
    return;
  }
  var res = callApi('/api/auth/login', 'post', JSON.stringify(creds), 'application/json');
  saveToken(res);
}

function pushTransactions() {
  var sheet = SpreadsheetApp.getActive().getSheetByName(SHEET_TX);
  if (!sheet) {
    throw new Error('Нет листа «Транзакции». Сначала выполните «Подготовить листы».');
  }
  var rows = sheet.getDataRange().getValues();
  for (var i = 1; i < rows.length; i++) {
    if (!rows[i][0] || rows[i][4] === 'ok') {
      continue;
    }
    var body = {
      date: formatCellDate(rows[i][0]),
      amount: Number(rows[i][1]),
      category: String(rows[i][2]),
      description: String(rows[i][3] || '')
    };
    var res = callApi('/api/transactions', 'post', JSON.stringify(body), 'application/json');
    sheet.getRange(i + 1, 5).setValue(res.code === 201 ? 'ok' : errorText(res));
  }
}

function pushBudgets() {
  var sheet = SpreadsheetApp.getActive().getSheetByName(SHEET_BUDGET);
  if (!sheet) {
    throw new Error('Нет листа «Бюджеты». Сначала выполните «Подготовить листы».');
  }
  var rows = sheet.getDataRange().getValues();
  for (var i = 1; i < rows.length; i++) {
    if (!rows[i][0] || rows[i][2] === 'ok') {
      continue;
    }
    var body = { category: String(rows[i][0]), limit: Number(rows[i][1]) };
    var res = callApi('/api/budgets', 'post', JSON.stringify(body), 'application/json');
    sheet.getRange(i + 1, 3).setValue(res.code === 201 ? 'ok' : errorText(res));
  }
}

function importCsvSheet() {
  var sheet = SpreadsheetApp.getActive().getSheetByName(SHEET_IMPORT);
  if (!sheet) {
    throw new Error('Нет листа «Импорт».');
  }
  var values = sheet.getDataRange().getValues();
  var lines = [];
  for (var i = 0; i < values.length; i++) {
    var cells = [];
    var empty = true;
    for (var j = 0; j < values[i].length; j++) {
      var cell = values[i][j];
      if (cell instanceof Date) {
        cell = formatCellDate(cell);
      }
      if (String(cell) !== '') {
        empty = false;
      }
      cells.push(String(cell).replace(/"/g, '""'));
    }
    if (!empty) {
      lines.push(cells.join(','));
    }
  }
  var res = callApi('/api/transactions/import', 'post', lines.join('\n'), 'text/csv');
  SpreadsheetApp.getUi().alert(res.code === 200 ? res.text : errorText(res));
}

function pullReport() {
  var ui = SpreadsheetApp.getUi();
  var from = ui.prompt('Начало периода', 'YYYY-MM-DD', ui.ButtonSet.OK_CANCEL);
  if (from.getSelectedButton() !== ui.Button.OK) {
    return;
  }
  var to = ui.prompt('Конец периода', 'YYYY-MM-DD', ui.ButtonSet.OK_CANCEL);
  if (to.getSelectedButton() !== ui.Button.OK) {
    return;
  }
  var res = callApi('/api/reports?from=' + encodeURIComponent(from.getResponseText()) + '&to=' + encodeURIComponent(to.getResponseText()), 'get');
  if (res.code !== 200) {
    ui.alert(errorText(res));
    return;
  }
  var report = JSON.parse(res.text);
  var sheet = SpreadsheetApp.getActive().getSheetByName(SHEET_REPORT);
  if (!sheet) {
    prepareSheets();
    sheet = SpreadsheetApp.getActive().getSheetByName(SHEET_REPORT);
  }
  sheet.clear();
  var rows = [['Категория', 'Потрачено', 'Лимит', 'Процент']];
  var categories = report.categories || [];
  for (var i = 0; i < categories.length; i++) {
    rows.push([categories[i].category, categories[i].spent, categories[i].limit, categories[i].percent]);
  }
  rows.push(['Итого', report.total, '', '']);
  sheet.getRange(1, 1, rows.length, 4).setValues(rows);
}

function pullTransactions() {
  var res = callApi('/api/transactions', 'get');
  if (res.code !== 200) {
    SpreadsheetApp.getUi().alert(errorText(res));
    return;
  }
  var items = JSON.parse(res.text);
  var sheet = SpreadsheetApp.getActive().getSheetByName(SHEET_TX);
  if (!sheet) {
    prepareSheets();
    sheet = SpreadsheetApp.getActive().getSheetByName(SHEET_TX);
  }
  sheet.clear();
  var rows = [['Дата', 'Сумма', 'Категория', 'Описание', 'Статус']];
  for (var i = 0; i < items.length; i++) {
    rows.push([items[i].date, items[i].amount, items[i].category, items[i].description, 'ok']);
  }
  sheet.getRange(1, 1, rows.length, 5).setValues(rows);
}

function askCredentials(title) {
  var ui = SpreadsheetApp.getUi();
  var email = ui.prompt(title, 'Email', ui.ButtonSet.OK_CANCEL);
  if (email.getSelectedButton() !== ui.Button.OK) {
    return null;
  }
  var password = ui.prompt(title, 'Пароль', ui.ButtonSet.OK_CANCEL);
  if (password.getSelectedButton() !== ui.Button.OK) {
    return null;
  }
  return { email: email.getResponseText(), password: password.getResponseText() };
}

function saveToken(res) {
  var ui = SpreadsheetApp.getUi();
  if (res.code !== 200 && res.code !== 201) {
    ui.alert(errorText(res));
    return;
  }
  var data = JSON.parse(res.text);
  PropertiesService.getUserProperties().setProperty('TOKEN', data.token);
  ui.alert('Токен сохранён в этой таблице.');
}

function callApi(path, method, payload, contentType) {
  var headers = {};
  var token = PropertiesService.getUserProperties().getProperty('TOKEN');
  if (token) {
    headers.Authorization = 'Bearer ' + token;
  }
  var options = {
    method: method,
    headers: headers,
    muteHttpExceptions: true
  };
  if (payload !== undefined) {
    options.payload = payload;
    options.contentType = contentType || 'application/json';
  }
  var res = UrlFetchApp.fetch(apiUrl() + path, options);
  return { code: res.getResponseCode(), text: res.getContentText() };
}

function apiUrl() {
  var url = PropertiesService.getScriptProperties().getProperty('API_URL');
  if (!url) {
    throw new Error('Укажите API_URL в свойствах скрипта.');
  }
  return String(url).replace(/\/$/, '');
}

function formatCellDate(value) {
  if (value instanceof Date) {
    return Utilities.formatDate(value, Session.getScriptTimeZone(), 'yyyy-MM-dd');
  }
  return String(value);
}

function errorText(res) {
  try {
    var body = JSON.parse(res.text);
    if (body.error) {
      return body.error;
    }
  } catch (err) {
  }
  return 'Ошибка ' + res.code;
}

function ensureSheet(book, name, header) {
  var sheet = book.getSheetByName(name);
  if (!sheet) {
    sheet = book.insertSheet(name);
  }
  if (sheet.getLastRow() === 0) {
    sheet.appendRow(header);
  }
}
