(() => {
  const inside = (root) => [...root.querySelectorAll('*')].reduce((n, e) => n + (e.shadowRoot ? textIn(e.shadowRoot) : 0), 0);
  const textIn = (root) => [...root.children].reduce((n, e) => n + (e.innerText ?? '').trim().length, 0) + inside(root);
  const frames = [...document.querySelectorAll('iframe')].reduce((n, f) => {
    try { return n + (f.contentDocument?.body?.innerText ?? '').trim().length; } catch { return n; }
  }, 0);
  const text = document.body ? document.body.innerText.trim().length + inside(document) + frames : 0;
  return { Loaded: document.readyState === 'complete', Text: text };
})()
