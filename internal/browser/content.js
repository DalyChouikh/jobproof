(() => {
  const address = location.href;
  const unfold = (root) => root.querySelectorAll('*').forEach((e) => {
    if (!e.shadowRoot) return;
    unfold(e.shadowRoot);
    e.shadowRoot.querySelectorAll('slot').forEach((s) => {
      const given = s.assignedNodes();
      if (given.length) s.replaceWith(...given);
    });
    e.prepend(...e.shadowRoot.childNodes);
  });
  unfold(document);
  document.querySelectorAll('iframe').forEach((f) => {
    try {
      const body = f.contentDocument?.body;
      if (!body?.innerText.trim()) return;
      const box = document.createElement('div');
      box.innerHTML = body.innerHTML;
      f.replaceWith(box);
    } catch { /* another site's frame stays a frame */ }
  });
  return { Address: address, Content: document.documentElement.outerHTML };
})()
