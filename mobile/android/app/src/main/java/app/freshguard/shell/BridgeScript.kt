package app.freshguard.shell

import org.json.JSONObject

/**
 * The document-start script that puts `window.freshguardShell` in place.
 *
 * It has to run before the page's own scripts, so it is injected by the shell
 * rather than served by the API: the SPA is one build for the browser and for
 * the app, and it must not carry a bridge stub the browser can never answer.
 */
object BridgeScript {

    fun build(shell: JSONObject): String = SCRIPT.replace(SHELL_PLACEHOLDER, shell.toString())

    private const val SHELL_PLACEHOLDER = "/*shell*/"

    private val SCRIPT = """
(function () {
  if (window.freshguardShell) { return; }

  var shell = /*shell*/;
  var pending = {};
  var sequence = 0;
  var channel = null;

  function receive(event) {
    var payload;
    try { payload = JSON.parse(event.data); } catch (error) { return; }
    if (!payload || typeof payload.id !== 'string') { return; }

    var waiter = pending[payload.id];
    if (!waiter) { return; }
    delete pending[payload.id];

    if (typeof payload.error === 'string') {
      waiter.reject(new Error(payload.error));
    } else {
      waiter.resolve(payload.result);
    }
  }

  // The listener object is injected per navigation and may land after this
  // script; attaching lazily keeps the first call from failing on a race.
  function attach() {
    var candidate = window.freshguardNative;
    if (!candidate || typeof candidate.postMessage !== 'function') { return false; }
    candidate.onmessage = receive;
    channel = candidate;
    return true;
  }

  function call(method, args) {
    return new Promise(function (resolve, reject) {
      if (!attach()) { reject(new Error('unavailable')); return; }

      sequence += 1;
      var id = 'fg-' + sequence;
      pending[id] = { resolve: resolve, reject: reject };

      var message = { id: id, method: String(method) };
      if (args !== undefined) { message.args = args; }
      channel.postMessage(JSON.stringify(message));
    });
  }

  shell.call = call;
  Object.freeze(shell.capabilities);
  Object.freeze(shell);
  Object.defineProperty(window, 'freshguardShell', {
    value: shell,
    writable: false,
    configurable: false,
    enumerable: true
  });

  attach();
  document.addEventListener('DOMContentLoaded', attach);
})();
""".trimIndent()
}
