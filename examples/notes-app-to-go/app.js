const form = document.querySelector('form');
const status = document.querySelector('[role=status]');
const notes = document.querySelector('ul');

async function refresh() {
  const response = await fetch('/api/notes');
  if (!response.ok) throw new Error('Could not load notes.');
  notes.replaceChildren(...(await response.json()).map((note) => {
    const item = document.createElement('li');
    item.textContent = note;
    return item;
  }));
}

form.addEventListener('submit', async (event) => {
  event.preventDefault();
  try {
    const response = await fetch('/api/notes', {
      method: 'POST',
      body: new FormData(form).get('note'),
    });
    if (!response.ok) throw new Error((await response.json()).error);
    form.reset();
    await refresh();
    status.textContent = 'Note saved.';
  } catch (error) {
    status.textContent = error.message;
  }
});
refresh().catch((error) => { status.textContent = error.message; });
