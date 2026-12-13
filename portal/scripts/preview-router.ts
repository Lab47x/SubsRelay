// The standalone review file navigates via fragments and never calls the Worker.
const hash = () => (window.location.hash.startsWith('#!/') ? window.location.hash.slice(2) : '/')
function go(next: string) {
  if (next === hash()) window.dispatchEvent(new Event('hashchange'))
  else window.location.hash = '!' + next
}
export const location = {
  get pathname() {
    return new URL(hash(), 'https://localhost').pathname
  },
  get search() {
    return new URL(hash(), 'https://localhost').search
  },
  get hash() {
    return new URL(hash(), 'https://localhost').hash
  },
  assign: go,
  replace: go,
  hostname: 'localhost',
  origin: 'https://localhost',
}
function memory() {
  const data = new Map<string, string>()
  return {
    getItem: (k: string) => data.get(k) || null,
    setItem: (k: string, v: string) => data.set(k, v),
    removeItem: (k: string) => data.delete(k),
  }
}
export const localStorage = memory(),
  sessionStorage = memory()
