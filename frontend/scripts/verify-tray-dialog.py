"""Offline Edge regression for a built Lite Web directory. No live Wails or API."""
import json
import mimetypes
import sys
from pathlib import Path
from urllib.parse import unquote, urlsplit

from playwright.sync_api import sync_playwright


def serve(route):
    url = urlsplit(route.request.url)
    if url.netloc != 'tray.test':
        return route.abort()
    file = (web / unquote(url.path.lstrip('/'))).resolve()
    if not file.is_relative_to(web):
        return route.abort()
    if url.path in ('/', '/login'):
        file = web / 'index.html'
    if file.is_file():
        mime = {'.js': 'text/javascript', '.css': 'text/css'}.get(file.suffix)
        return route.fulfill(path=file, content_type=mime or mimetypes.guess_type(file)[0] or 'application/octet-stream')
    return route.fulfill(json={'success': True, 'data': {}})


def ratio(a, b):
    def luminance(rgb):
        def linear(x):
            return x / 12.92 if x <= .04045 else ((x + .055) / 1.055) ** 2.4
        return .05 + sum(linear(c / 255) * w for c, w in zip(rgb, [.2126, .7152, .0722]))
    lo, hi = sorted(map(luminance, (a, b)))
    return round(hi / lo, 3)


def check(page, mode, reduce):
    page.emulate_media(reduced_motion='reduce' if reduce else 'no-preference')
    page.evaluate("""mode => {
        document.documentElement.setAttribute('theme-mode', mode)
        window.motion = []
        window.draft.focus()
    }""", mode)
    actions = page.locator('.tray-close__actions button:visible')

    def open_dialog(key, kind='choose'):
        page.evaluate("args => window.bus['lanrag:close:request'](...args)", [key, kind])
        page.wait_for_function("id => replies.some(r => r[0]===id && r[1]==='opened')", arg=key)
        assert actions.first.evaluate('b=>b===document.activeElement')
        assert actions.evaluate_all("""buttons => buttons.length >= 2 && buttons.every(b => {
            const r=b.getBoundingClientRect()
            return b.contains(document.elementFromPoint(r.x+r.width/2, r.y+r.height/2))
        })"""), 'unreachable actions underneath the body overlay'

    def closed(expected):
        page.wait_for_function("!document.querySelector('.tray-close__actions')?.getClientRects().length")
        assert page.evaluate('replies.at(-1)') == expected
        assert page.evaluate("document.activeElement===draft && draft.value==='saved draft' && !window.leaks")

    key = mode + str(reduce)
    page.mouse.move(3, 3)
    open_dialog(key)
    menu = page.evaluate('window.theme')
    rgb = lambda field: list(menu[field].to_bytes(3, 'little'))
    ratios = {k: min(ratio(rgb(k), rgb(bg)) for bg in ['surface', 'hover']) for k in ['brand', 'danger']}
    assert ratios['brand'] >= 3 and ratios['danger'] >= 4.5
    assert menu['motion'] == (0 if reduce else 150)
    fg, bg = actions.last.evaluate("""b => [getComputedStyle(b).color,getComputedStyle(b).backgroundColor]
        .map(c=>c.match(/\\d+/g).map(Number))""")
    ratios['primary'] = ratio(fg, bg)
    assert ratios['primary'] >= 4.5
    page.keyboard.press('Shift+Tab')
    assert page.locator('.tray-close__remember').evaluate('b=>b===document.activeElement')
    page.keyboard.press('Tab')
    assert actions.first.evaluate('b=>b===document.activeElement')
    for _ in range(5):
        page.keyboard.press('Tab')
    assert actions.first.evaluate('b=>b===document.activeElement')
    page.mouse.click(3, 3)
    assert actions.count() == 3
    page.locator('.tray-close__remember').click()
    actions.nth(1).click()
    assert actions.count() == 2 and actions.first.evaluate('b=>b===document.activeElement')
    assert actions.first.evaluate("b=>b.closest('dialog:modal')?.contains(b)")
    # Wait for the default-to-danger color transition before measuring.
    actions.last.evaluate("b=>Promise.all(b.getAnimations().map(a=>a.finished.catch(()=>{})))")
    fg, bg = actions.last.evaluate("""b => [getComputedStyle(b).color,getComputedStyle(b).backgroundColor]
        .map(c=>c.match(/\\d+/g).map(Number))""")
    ratios['confirm'] = ratio(fg, bg)
    assert ratios['confirm'] >= 4.5
    assert page.evaluate("replies.at(-1)[1]==='opened'")
    page.keyboard.press('Escape')
    closed([key, 'cancel', False])
    motion = page.evaluate('window.motion')
    print(json.dumps(dict(mode=mode, reduced=reduce, ratios=ratios, animations=motion)), flush=True)
    assert not motion if reduce else {'tDialogZoomIn', 'tDialogZoomOut'} <= set(motion)
    open_dialog(key + 'b')
    actions.first.click()
    closed([key + 'b', 'cancel', False])
    open_dialog(key + 'c')
    page.locator('.tray-close__remember').click()
    actions.nth(1).click()
    actions.last.click()
    closed([key + 'c', 'exit', True])
    open_dialog(key + 'd')
    actions.last.click()
    closed([key + 'd', 'background', False])
    for kind in ('quit', 'unavailable'):
        open_dialog(key + kind, kind)
        assert actions.count() == 2 and not page.locator('.tray-close__remember:visible').count()
        page.keyboard.press('Enter')
        closed([key + kind, 'cancel', False])


if __name__ == '__main__':
    web = Path(sys.argv[1]).resolve(strict=True)
    with sync_playwright() as pw:
        browser = pw.chromium.launch(channel='msedge', headless=True, args=['--disable-background-networking'])
        ctx = browser.new_context(locale='zh-CN', viewport={'width': 600, 'height': 515}, service_workers='block')
        ctx.route('**/*', serve)
        p = ctx.new_page()
        p.set_default_timeout(14000)
        p.add_init_script("""window.bus={};window.replies=[];window.runtime={
            EventsOn:(k,fn)=>{bus[k]=fn;return ()=>delete bus[k]},
            EventsEmit:(k,...args)=>{if(k==='lanrag:tray:theme')window.theme=JSON.parse(args[0]||'null')
              else if(k==='lanrag:close:reply')replies.push(args)}
        }""")
        p.goto('https://tray.test/login')
        p.wait_for_function("!!window.bus['lanrag:close:request']")
        p.evaluate("""() => {
            const draft = document.createElement('input')
            draft.id='draft';draft.value='saved draft'
            const overlay = document.createElement('div')
            overlay.style.cssText='position:fixed;inset:0;z-index:10001'
            overlay.onclick=()=>window.leaks=true
            document.body.append(draft, overlay)
            document.addEventListener('animationstart', e=>{
                if (e.target.matches('.t-dialog,.t-dialog__mask')) window.motion.push(e.animationName)
            })
        }""")
        for theme in ('light', 'dark'):
            for reduced in (False, True):
                check(p, theme, reduced)
        # An unreachable panel must leave the native timeout armed.
        p.evaluate("""() => {
            document.elementFromPoint = () => document.body
            bus['lanrag:close:request']('covered', 'choose')
        }""")
        p.wait_for_timeout(550)
        assert p.evaluate("replies.every(r=>r[0]!=='covered')")
        p.evaluate("bus['lanrag:close:request']('covered', 'dismiss')")
        p.wait_for_function("!document.querySelector('dialog.tray-close:modal')")
        assert p.evaluate("document.activeElement===draft")
        browser.close()
