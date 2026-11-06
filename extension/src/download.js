/**
 * Saving generated workbooks from the side panel (B4: the client produces the
 * file, the server only hands out pages of data).
 *
 * `export.js` defaults to `<a download>`, which works on an ordinary page but is
 * unreliable in an MV3 side panel. Here the bytes go through the background
 * service worker's `chrome.downloads` (03 §9 grants the permission), with the
 * `<a download>` path kept as the fallback outside the extension.
 *
 * Loaded as a plain script; no build step.
 */
(function (global) {
  'use strict';

  function bytesOf(workbook, XLSX) {
    return XLSX.write(workbook, { bookType: 'xlsx', type: 'array' });
  }

  function toBase64(buf) {
    var bytes = new Uint8Array(buf);
    var out = '';
    // Chunked so a 2000-row workbook does not blow the argument limit.
    for (var i = 0; i < bytes.length; i += 0x8000) {
      out += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
    }
    return btoa(out);
  }

  /**
   * save(name, workbook, XLSX)
   *
   * Returns a promise when the background relay is used, undefined otherwise.
   */
  function save(name, workbook, XLSX) {
    var buf = bytesOf(workbook, XLSX);
    var fileName = name && /\.xlsx$/i.test(name) ? name : (name || 'export') + '.xlsx';
    var hasChrome = typeof chrome !== 'undefined' && chrome.runtime && chrome.runtime.sendMessage;

    if (hasChrome) {
      var type = 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet';
      return new Promise(function (resolve, reject) {
        chrome.runtime.sendMessage({
          __broker: true,
          kind: 'download',
          fileName: fileName,
          mimeType: type,
          dataBase64: toBase64(buf),
        }, function (reply) {
          if (reply && reply.ok) resolve(reply);
          else reject(new Error((reply && reply.error) || '下载失败'));
        });
      });
    }

    // Plain page fallback: hand it to the browser as a blob download.
    var blob = new Blob([buf], { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' });
    var url = URL.createObjectURL(blob);
    var a = document.createElement('a');
    a.href = url;
    a.download = fileName;
    a.click();
    setTimeout(function () { URL.revokeObjectURL(url); }, 0);
    return Promise.resolve({ ok: true, fileName: fileName, via: 'anchor' });
  }

  var api = { save: save, toBase64: toBase64 };
  if (typeof module === 'object' && module.exports) module.exports = api;
  else global.MSFVDownload = api;
})(typeof self !== 'undefined' ? self : this);
