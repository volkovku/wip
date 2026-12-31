import assert from 'node:assert/strict'
import {execFileSync, spawn} from 'node:child_process'
import {readlinkSync, writeFileSync} from 'node:fs'
import {createRequire} from 'node:module'
import {join} from 'node:path'

const [binary, prefix, firefox, mode, selected, evidence] = process.argv.slice(2)
const quick = mode === "quick"
const capture = evidence === "1"
const require = createRequire(join(prefix, 'package.json'))
const packageDir = join(prefix, 'node_modules', 'puppeteer-core')
assert.equal(require(join(packageDir, 'package.json')).version, '26.3.0')
const puppeteer = require(packageDir)
const dir = process.cwd()
assert(process.env.WIP_BROWSER_PARENT_NET, 'Use scripts/test-dashboard.sh')
assert.notEqual(readlinkSync('/proc/self/ns/net'), process.env.WIP_BROWSER_PARENT_NET,
  'The browser suite requires an isolated network namespace')
assert.match(dir, /^\/var\/tmp\/wip-browser\.[a-zA-Z0-9]+$/, 'Use scripts/test-dashboard.sh')
for (const key of ['XDG_CONFIG_HOME', 'XDG_DATA_HOME', 'XDG_RUNTIME_DIR', 'XDG_CACHE_HOME']) {
  assert.equal(process.env[key]?.startsWith(dir + '/'), true, 'Expected private ' + key)
}

function cli(...args) {
  return execFileSync(binary, args, {encoding: 'utf8', timeout: 30000}).trim()
}

assert.equal(cli('server-state'), 'stopped')
const launch = cli('server-start')
let browser, page
try {
  const {state,endpoint} = JSON.parse(cli('server-state','--json'))
  assert.equal(state,'running')
  assert.equal(launch,endpoint)
  assert.match(endpoint,/^http:\/\/127\.0\.0\.1:\d+\/rpc$/)
  const origin = new URL(endpoint).origin
  const root = origin+'/dashboard/'
  console.log('Private fixture',root)
  browser=await puppeteer.launch({browser:'firefox',executablePath: firefox,
    userDataDir:dir+'/profile',headless:true,defaultViewport:{width:1440,height:920},
    extraPrefsFirefox:{'browser.translations.enable':false,'network.prefetch-next':false,
      'network.captive-portal-service.enabled':false,'network.connectivity-service.enabled':false,
      'network.dns.disablePrefetch':true}})
  page=await browser.newPage()
  const errors = []
  page.setDefaultTimeout(12000)
  page.on('pageerror', e=>{
    if (String(e).includes(origin+'/favicon.ico') && String(e).includes('img-src')) return
    errors.push(String(e))
  })
  page.on('request', req=>{
    if (/^https?:/.test(req.url()) && !req.url().startsWith(origin+'/')) errors.push('External request '+req.url())
  })
  await page.evaluateOnNewDocument(()=>{
    window.violations=[]
    document.addEventListener('securitypolicyviolation',e=>{if(e.blockedURI!==location.origin+'/favicon.ico') window.violations.push([e.violatedDirective,e.blockedURI])})
  })

  const live=()=>page.waitForFunction(()=>document.querySelector('[role=status]')?.textContent.trim()==='Live')
  const go=async url=>{
    const response=await page.goto(url,{waitUntil:'domcontentloaded'})
    assert.equal(response.status(),200)
    if(await page.$('script[src$="/index.js"]')) await live()
  }
  async function navigate(action) {
    const [response]=await Promise.all([page.waitForNavigation({waitUntil:'domcontentloaded'}),action()])
    if(await page.$('script[src$="/index.js"]')) await live()
    return response
  }
  const clickLink=selector=>navigate(()=>page.click(selector))
  const value=selector=>page.$eval(selector,el=>el.value)
  const visibleText=()=>page.evaluate(()=>document.body.innerText)
  const waitText=text=>page.waitForFunction(t=>document.body.innerText.includes(t),{},text)
  const widths = quick ? [1440, 320] : [1920, 1440, 1024, 768, 576, 375, 320]
  const resize=async width=>{
    await page.setViewport({width,height:width>500?920:820})
    await page.evaluate(()=>new Promise(r=>requestAnimationFrame(()=>requestAnimationFrame(r))))
  }
  async function inspect(name, options={}) {
    const sizes=[]
    for(const width of widths) {
      await resize(width)
      const metrics=await page.evaluate(()=>{
        const doc=document.documentElement
        const rect=el=>el.getBoundingClientRect()
        const surface=document.querySelector('main')||document.querySelector('dialog')||document.querySelector('header')||document.body
        const items=Array.from(document.querySelectorAll('body *')).filter(el=>el.clientWidth && rect(el).right>doc.clientWidth+1 && !el.closest('pre'))
        const example=Array.from(document.querySelectorAll('pre')).find(p=>p.clientWidth && p.scrollWidth > p.clientWidth)
        const scrolling=example && ['auto','scroll'].includes(getComputedStyle(example).overflowX)
        return {width:innerWidth,client:doc.clientWidth,scroll:doc.scrollWidth,surface:Math.round(rect(surface).width),
          exampleScrolling:!!scrolling,overflow:items.slice(0,5).map(el=>[el.tagName,el.id,el.className]),
          tabler:getComputedStyle(doc).getPropertyValue('--tblr-blue').trim(),csp:window.violations}
      })
      sizes.push([metrics.width,metrics.surface])
      if(capture && (width===1440 || width===320)) await page.screenshot({path:dir+'/screens/'+name+'-'+width+'.png'})
      assert.equal(metrics.width,width)
      assert(metrics.tabler, name+' is missing the Tabler CSS')
      assert(metrics.scroll<=metrics.client+1 && metrics.surface>=metrics.client-40,name+' '+JSON.stringify(metrics))
      if (options.example && width<=375) assert(metrics.exampleScrolling,name+' needs locally scrolling example '+JSON.stringify(metrics))
      assert.deepEqual(metrics.csp,[], name+' CSP')
    }
    await resize(1440)
    console.log(name, 'viewport/surface', JSON.stringify(sizes))
  }

  const create=(project,title)=>cli('session-start','--project-id',project,'--branch','feature/navigation','--working-tree','/missing/'+project,'--issue',title)
  const session=(id,...args)=>cli(...args,'--session-id',id)
  const sessionUrl=id=>root+'session/'+id

  async function checkLiveDecisionFocus() {
    const file=dir+'/focus.md'
    writeFileSync(file, '# Focus\n## Task 1 First\n')
    const id=create('Focus','Focus after a decision')
    session(id,'plan-import',file)
    await go(root)
    const rowApproval='#approve-'+id
    const checkbox='#select-'+id
    const assertFocus=async selector=>{
      assert(await page.$eval(selector,el=>el===document.activeElement && !el.disabled),
        'Live decision should restore focus to the session checkbox')
    }
    await page.focus(rowApproval)
    await assertFocus(rowApproval)
    session(id,'plan-approve','--revision','1')
    await page.waitForSelector(rowApproval+':disabled')
    await assertFocus(checkbox)
    session(id,'plan-draft')
    await page.waitForSelector(rowApproval+'[data-revision="2"]')
    await page.focus(checkbox)
    await page.keyboard.press('Space')
    await waitText('1 selected')
    await page.focus('#approve-selected')
    await assertFocus('#approve-selected')
    session(id,'plan-edit','--goal','Changed draft')
    await page.waitForSelector(rowApproval+'[data-revision="3"]')
    await waitText('0 selected')
    await assertFocus(checkbox)
    await clickLink('a[href="/dashboard/session/'+id+'/delete"]')
    await clickLink('form[method="post"] button')
    console.log('Keyboard focus survives external approval and a superseded sole selection')
  }

  async function checkQueuedApproval() {
    const file=dir+'/queued.md'
    writeFileSync(file, '# Queued\n## Task 1 First\n')
    const first=create('A','First')
    const queued=create('B','Queued')
    for (const id of [first,queued]) session(id,'plan-import',file)
    await go(root)
    const filter='#projects input[value="QQ"]'
    await page.click('#select-'+first)
    await page.click('#select-'+queued)
    await page.evaluate(()=>{
      const request=window.fetch
      window.fetch=async (url,options)=>{
        if (options?.method==='POST' && !window.releaseApproval) {
          await new Promise(resolve=>{ window.releaseApproval=resolve })
        }
        return request(url,options)
      }
    })
    await page.click('#approve-selected')
    await page.waitForFunction(()=>!!window.releaseApproval)
    await page.evaluate(()=>{ window.beforeRefresh=document.querySelector('#approve-selected') })
    session(first,'comment-add','Live change during approval')
    await page.waitForFunction(()=>!window.beforeRefresh.isConnected)
    assert(await page.$eval('#approve-selected',el=>el.disabled))
    await page.$eval(filter,el=>el.click())
    const hidden=await page.$eval('#select-'+queued,el=>!!el.closest('[hidden]') || !el.checked)
    await page.evaluate(()=>window.releaseApproval())
    await page.waitForFunction(()=>document.querySelector('#action-result').textContent.includes('approved'))
    assert.match(session(first,'plan-show'),/approved/)
    assert.match(session(queued,'plan-show'),hidden?/pending/:/approved/,'A hidden or unchecked session cannot be approved')
    await page.click('#clear-projects')
    for (const id of [first,queued]) {
      await clickLink('a[href="/dashboard/session/'+id+'/delete"]')
      await clickLink('form[method="post"] button')
    }
    console.log('Queued approval respects project filters during live refresh')
  }

  async function checkSessionClock(id) {
    const overview=await browser.newPage()
    await overview.goto(sessionUrl(id),{waitUntil:'domcontentloaded'})
    await overview.waitForFunction(()=>document.querySelector('[role=status]')?.textContent==='Live')
    const clock='[data-work-time]'
    const indexClock='[data-session-id="'+id+'"] '+clock
    const pages=[[page,indexClock],[overview,clock]]
    const expect=async (text,running)=>{
      for (const [tab,selector] of pages) {
        await tab.waitForFunction((s,label,live)=>{
          const el=document.querySelector(s)
          return el?.textContent===label && el.hasAttribute('data-since')===live
        },{},selector,text,running)
      }
    }
    await expect('0s',false)
    session(id,'task-start','1','--actor','Agent')
    for (const [tab,selector] of pages) {
      await tab.waitForSelector(selector+'[data-since]')
      await tab.waitForFunction(s=>document.querySelector(s)?.textContent!=='0s',{},selector)
    }
    session(id,'session-pause','--reason','Waiting')
    for (const [tab,selector] of pages) {
      await tab.waitForSelector(selector,{hidden:true})
      await tab.waitForSelector('.bg-yellow-lt')
    }
    session(id,'session-resume')
    session(id,'task-done','1')
    await page.waitForSelector(indexClock+':not([data-since])')
    const idle=await page.$eval(indexClock,el=>el.textContent)
    await expect(idle,false)
    session(id,'session-review',JSON.stringify({reporter:'reviewer',revision:1,decision:'approved',findings:[]}))
    session(id,'session-finish')
    await waitText('Completed')
    await overview.waitForSelector('.bg-green-lt')
    await expect(idle,false)
    await go(root)
    await expect(idle,false)
    await overview.close()
    console.log('Both session clocks tick, hide on pause, hold idle and freeze after completion and reload')
  }

  async function checkProjectApproval() {
    await go(root)
    await waitText('wip session-start')
    const file=dir+'/approval.md'
    writeFileSync(file, '# Approval\n## Task 1 First\n')
    const first=create('A','Duplicate issue')
    const other=create('B','Duplicate issue')
    const stale=create('C','Duplicate issue')
    for (const id of [first,stale]) session(id,'plan-import',file)
    const select=id=>'#select-'+id
    const approve=id=>'#approve-'+id
    const row=id=>'[data-session-id="'+id+'"]'
    const group=project=>'#projects input[value="'+Buffer.from(project).toString('base64url')+'"]'
    await page.waitForSelector(approve(stale)+'[data-approval]')
    await page.click(group('A'))
    await page.click(group('C'))
    assert(!(await visibleText()).includes(other))
    assert(await page.$eval('#approve-selected',el=>el.disabled))
    assert(await page.$eval('#delete-selected',el=>el.disabled))
    assert(await page.$eval(approve(other),el=>el.disabled))
    for (const [selector,label] of [[approve(first),'Approve plan revision 1'],[row(first)+' a[title]','Delete session']]) {
      assert(await page.$eval(selector,(el,name)=>el.title===name && el.getAttribute('aria-label')===name,label))
    }
    await page.focus(select(first))
    await page.keyboard.press('Space')
    await page.click(select(stale))
    await waitText('2 selected')
    await page.click('#clear-projects')
    await page.click(select(other))
    await waitText('3 selected')
    await inspect('selected')
    const columns=await page.$$eval('[data-session-id]',rows=>rows.map(row=>[
      row.querySelector('.project-branch').getBoundingClientRect().left,
      row.querySelector('.badge').getBoundingClientRect().left
    ]))
    for (const coords of columns) assert.deepEqual(coords,columns[0],'Desktop session columns align')
    await page.focus(select(first))
    const reordered=create('A','New row')
    await waitText(reordered)
    assert(await page.$eval(select(first),el=>el===document.activeElement && el.checked))
    session(first,'comment-add','Refresh')
    await page.waitForFunction(id=>document.querySelector('[data-session-id]').dataset.sessionId===id,{},first)
    session(stale,'plan-edit','--goal','Newer')
    await page.waitForSelector(approve(stale)+'[data-revision="2"]')
    await waitText('2 selected')
    assert(await page.$eval(select(first),el=>el.checked))
    assert(!await page.$eval(select(stale),el=>el.checked))
    await page.click('#approve-selected')
    await waitText('1 approved, 1 skipped')
    await page.waitForSelector(approve(first)+':disabled')
    assert.match(session(first,'plan-show'),/approved/)
    assert.match(session(stale,'plan-show'),/pending/)
    if (!quick) await scenario("timers", () => checkSessionClock(first))
    const full=sessionUrl(stale)+'/plan?revision=2'
    await go(full)
    assert(await page.$('#approve-plan'))
    assert(await page.$('a[href="/dashboard/session/'+stale+'"]'))
    await clickLink('a[href="/dashboard/"]')
    await page.focus(approve(stale))
    await page.keyboard.press('Enter')
    await waitText('1 approved, 0 skipped')
    assert.match(session(stale,'plan-show'),/approved/)
    await go(full)
    assert.equal(await page.$('#approve-plan'),null)
    if (quick) return
    await go(root)
    await page.click(select(other))
    await page.click(group('A'))
    await waitText('0 selected')
    await page.click(group('C'))
    await page.click(select(first))
    await page.click(select(stale))
    await clickLink('#delete-selected')
    assert.match(await visibleText(),/finished/)
    assert((await visibleText()).includes(first) && (await visibleText()).includes(stale))
    assert(!(await visibleText()).includes(other))
    await inspect('bulk-delete')
    await clickLink('a[href="/dashboard/"]')
    await waitText(first)
    assert.equal(await page.$$eval('#projects input:checked',els=>els.length),2)
    await page.click(select(first))
    await page.click(select(stale))
    await clickLink('#delete-selected')
    session(stale,'session-status')
    const staleReply=await clickLink('form[method="post"] button')
    assert.equal(staleReply.status(),409)
    assert.match(await visibleText(),/changed/)
    assert((await visibleText()).includes(first) && (await visibleText()).includes(stale))
    const tabs=await Promise.all([first,stale].map(async id=>{
      const tab=await browser.newPage()
      await tab.goto(sessionUrl(id),{waitUntil:'domcontentloaded'})
      await tab.waitForFunction(()=>document.querySelector('[role=status]')?.textContent==='Live')
      return tab
    }))
    await clickLink('form[method="post"] button')
    for (const tab of tabs) {
      await tab.waitForFunction(url=>location.href===url,{},root)
      await tab.close()
    }
    assert.equal(await page.$$eval('#projects input:checked',els=>els.length),1)
    assert.match(await visibleText(),/A \(1\)/)
    assert(!(await visibleText()).includes(first) && !(await visibleText()).includes(stale))
    await page.click('#clear-projects')
    assert(!await page.$eval(select(other),el=>el.checked))
    for (const id of [reordered,other]) {
      await clickLink('a[href="/dashboard/session/'+id+'/delete"]')
      await clickLink('form[method="post"] button')
    }
    await waitText('wip session-start')
    console.log('Mixed approval, superseded selection, row approval, filtering, bulk conflict, cancellation, confirmation, open tabs and empty state passed')
  }

  async function checkProjects() {
    await go(root)
    assert.match(await visibleText(),/wip session-start/)
    await inspect('empty')
    const id=create('A','Keep the selected link visible')
    const other=create('B','Preserve notes when a book is closed')
    const remove=create('C','Keep the selected link visible')
    await waitText(remove)
    const choose=project=>'#projects input[value="'+Buffer.from(project).toString('base64url')+'"]'
    await page.focus(choose('A'))
    await page.keyboard.press('Space')
    await page.click(choose('C'))
    const update=create('A','Restore the last reading position')
    await waitText(update)
    const visible=await visibleText()
    assert(visible.includes(id) && visible.includes(remove) && !visible.includes(other))
    assert.equal(await page.$$eval('#projects input:checked',els=>els.length),2)
    await inspect('filtered')
    await page.click('#clear-projects')
    await waitText(other)
    assert.equal(await page.$$eval('#projects input:checked',els=>els.length),0)
    assert.match(await page.$eval('time',el=>el.innerText),/^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d$/)
    await inspect('projects')
    const deleteSelector='a[href="/dashboard/session/'+remove+'/delete"]'
    await clickLink(deleteSelector)
    await waitText(remove)
    await inspect('delete')
    await clickLink('a[href="/dashboard/session/'+remove+'"]')
    assert.equal(page.url(),sessionUrl(remove))
    await go(root)
    await waitText(remove)
    await clickLink(deleteSelector)
    session(remove,'comment-add','Concurrent update')
    const stale=await clickLink('form[method="post"] button')
    assert.equal(stale.status(),409)
    assert.match(await visibleText(),/changed/i)
    await inspect('stale')
    const deleted=await browser.newPage()
    await deleted.goto(sessionUrl(remove)+'/activity',{waitUntil:'domcontentloaded'})
    await deleted.waitForFunction(()=>document.querySelector('[role=status]')?.textContent==='Live')
    await clickLink('form[method="post"] button')
    await deleted.waitForFunction(url=>location.href===url,{},root)
    await deleted.close()
    await waitText(id)
    assert.equal(page.url(),root)
    assert(!(await visibleText()).includes(remove))
    console.log('A+C live selection, Clear selection, local time, cancel, stale retry, confirmed removal of only C passed')
    const planFile=dir+'/plan.md'
    const longExample='  chapter    '+'0123456789'.repeat(28)
    writeFileSync(planFile,[
      '# Keep the selected link visible',
      'Restore the reading position after the window changes size.',
      '## Requirement 1','Preserve keyboard focus when possible.',
      '## Task 1 Preserve link selection','Select the second link, then resize the window.',
      '### Examples',longExample,
      '### Criterion 1','The link remains selected.',
      '## Task 2 Check the navigation history','Return to the first chapter.',
      '## Task 3 Review the result','Verify the active chapter and page number.'
    ].join('\n')+'\n')
    const details=sessionUrl(id)
    const activity=details+'/activity'
    await go(details)
    await waitText('No plan')
    assert.equal(await page.$('#full-plan'),null)
    await clickLink('#activity-link')
    assert.equal(page.url(),activity)
    assert.equal(await page.$eval('header a:last-child',el=>el.href),details)
    assert.equal(await page.$('#task-1'),null)
    await clickLink('header a:last-child')
    assert.equal(page.url(),details)
    session(id,'plan-import',planFile)
    await waitText('Plan 1 pending')
    const preview=session(id,'plan-preview')
    assert(preview.includes('Keep the selected link visible') && !preview.includes('/dashboard/'))
    const plan=details+'/plan?revision='
    assert.equal(await value('#revision'),'latest')
    assert.equal(await page.$('#timeline'),null)
    await inspect('session')
    await page.click('#task-1 summary')
    assert(await page.$eval('#task-1',el=>el.open))
    await inspect('expanded',{example:true})
    await go(plan+'latest')
    const checkPlan=async pending=>{
      const text=await visibleText()
      assert(text.includes('Revision 1') && text.includes('Approval '+(pending?'pending':'approved')))
      assert.equal(!!await page.$('#approve-plan'),pending)
      if (pending) assert(text.includes(id))
      for (const [label,url] of [['Projects',root],['Session',details]]) {
        const link=await page.evaluate(l=>[...document.links].find(a=>a.textContent.trim()===l)?.href,label)
        assert.equal(link,url)
      }
    }
    await checkPlan(true)
    await inspect('pending',{example:true})
    await scenario("translation", async () => {
      await page.focus('#russian')
      await page.keyboard.press('Enter')
      await page.waitForFunction(()=>document.querySelector('#russian').getAttribute('aria-pressed')==='true' ||
        /unavailable|changed/i.test(document.querySelector('#translation-status').textContent),{timeout:55000})
      assert.equal(await page.$eval('#russian',b=>b.getAttribute('aria-pressed')),'true',await visibleText())
      assert.match(await page.$eval('h1',e=>e.innerText),/[а-яё]/i)
      await checkPlan(true)
      await inspect('translated',{example:true})
      await page.click('#original')
      await waitText('Keep the selected link visible')
      await checkPlan(true)
    })
    await clickLink('#approve-plan')
    await go(plan+'1')
    await checkPlan(false)
    await inspect('approved',{example:true})
    const tick=async()=>{
      await page.waitForSelector('[data-progress="1"][data-since]')
      const before=await page.$eval('[data-progress="1"]',el=>el.textContent)
      await page.waitForFunction(text=>document.querySelector('[data-progress="1"]').textContent!==text,{},before)
    }
    await go(details)
    await page.click('#task-1 summary')
    await page.focus('#task-1 summary')
    session(id,'task-start','1','--actor','Mia')
    await waitText('Claimed by Mia')
    assert(await page.$eval('#task-1',el=>el.open && el.contains(document.activeElement)))
    await tick()
    await inspect('active')
    await page.focus('#activity-link')
    await navigate(()=>page.keyboard.press('Enter'))
    assert.equal(page.url(),activity)
    assert.equal(await value('#page-size'),'50')
    assert.equal(await value('#task-filter'),'')
    assert.equal(await page.$eval('#timeline-link',el=>el.getAttribute('aria-current')),'page')
    assert.equal(await page.$('#task-1'),null)
    const call='article a[href*="#call-"]'
    const target=await page.$eval(call,el=>el.href)
    await clickLink(call)
    assert.equal(page.url(),target)
    assert(await page.$(new URL(target).hash))
    await go(target.replace('/activity?','?'))
    assert.equal(page.url(),target)
    await clickLink('#timeline-link')
    for(let i=1;i<=21;i++) session(id,'comment-add','Chapter '+i+' verified')
    session(id,'comment-add','https://invalid.example/'+'x'.repeat(230))
    await waitText('https://invalid.example/')
    await inspect('timeline')
    await navigate(()=>page.select('#page-size','20'))
    await clickLink('#next-page')
    assert(await page.$('#prev-page'))
    await clickLink('#prev-page')
    await clickLink('#commands-link')
    assert.equal(await value('#page-size'),'20')
    assert(await page.$('article[id^="call-"]'))
    await inspect('commands')
    await navigate(()=>page.select('#task-filter','1'))
    await clickLink('#steps-link')
    assert.equal(await value('#task-filter'),'1')
    assert(await page.$('article[id^="step-"]'))
    await inspect('steps')
    const filtered=page.url()
    await navigate(()=>page.reload({waitUntil:'domcontentloaded'}))
    assert.equal(await value('#task-filter'),'1')
    assert.equal(await value('#page-size'),'20')
    session(id,'step-start','Live change while reading','--task-id','1')
    await waitText('Live change while reading')
    assert.equal(page.url(),filtered)
    assert.equal(await value('#task-filter'),'1')
    await navigate(()=>page.select('#task-filter','2'))
    await waitText('No steps')
    await inspect('no-steps')
    await clickLink('#timeline-link')
    assert.equal(await value('#task-filter'),'2')
    await clickLink('header a:last-child')
    assert.equal(page.url(),details)
    await clickLink('#activity-link')
    await clickLink('header a[href="/dashboard/"]')
    assert.equal(page.url(),root)
    console.log('Live focus, task state and clock, Timeline paging, Commands, Steps, filters, empty results and offline preview passed')
    console.log('Pending, Russian, Original, approved numbered plan with navigation and live badge passed')
    assert.deepEqual(errors,[])
  }

  // Check keyboard navigation and approval while the translated view is open.
  async function checkKeyboard() {
    const id=create('Reader','Follow the selected book')
    const details=sessionUrl(id)
    const plan=details+'/plan?revision='
    const path=dir+'/plan.md'
    writeFileSync(path,'# Find the selected link\n## Task 1 Preserve link selection\nSelect the second link.\n## Task 2 Check history\n')
    session(id,'plan-import',path)
    const press=async (selector,key='Enter')=>{
      await page.focus(selector)
      await page.keyboard.press(key)
    }
    async function checkKeyboardLinks() {
      await page.keyboard.press('Tab')
      const getFocus=()=>page.evaluate(()=>{
        const el=document.activeElement
        const style=getComputedStyle(el)
        const rect=el.getBoundingClientRect()
        return [el.href,el.id,el.textContent.trim().slice(0,18),rect.left>=0 && rect.right<=innerWidth,style.outlineStyle,style.boxShadow]
      })
      for (const href of [root, details]) {
        const current=await getFocus()
        console.log('Keyboard focus',current)
        assert.equal(current[0],href)
        assert(current[3])
        assert(current[4]!=='none'||current[5]!=='none')
        await page.keyboard.press('Tab')
      }
      assert.equal((await getFocus())[1],'original')
    }
    const russian=async ()=>{
      await press('#russian')
      await page.waitForFunction(()=>document.querySelector('#russian').getAttribute('aria-pressed')==='true',{timeout:55000})
      assert.match(await page.$eval('h1',e=>e.innerText),/[а-яё]/i)
      assert.equal(await page.$$eval('#russian',els=>els.length),1)
    }
    await resize(320)
    await go(plan+'latest')
    await checkKeyboardLinks()
    await russian()
    assert((await visibleText()).includes(id))
    await navigate(()=>press('#approve-plan'))
    await waitText('Approval approved')
    assert.equal(page.url(),plan+'1')
    assert.equal(await page.$('#approve-plan'),null)
    await go(plan+'1')
    await checkKeyboardLinks()
    await russian()
    session(id,'task-start','1','--actor','Mia')
    const ticking=async ()=>{
      await page.waitForSelector('[data-progress="1"][data-since]')
      const before=await page.$eval('[data-progress="1"]',el=>el.textContent)
      await page.waitForFunction(text=>document.querySelector('[data-progress="1"]').textContent!==text,{},before)
    }
    await ticking()
    assert.match(await page.$eval('h1',e=>e.innerText),/[а-яё]/i)
    await inspect('translated-active')
    await press('#original')
    await waitText('Find the selected link')
    await ticking()
    await press('#russian')
    await press('#original')
    await page.waitForFunction(()=>document.querySelector('#original').getAttribute('aria-pressed')==='true')
    await inspect('original-active')
    await navigate(()=>press('a[href="/dashboard/session/'+id+'"]'))
    assert.equal(page.url(),details)
    await navigate(()=>press('a[href="/dashboard/"]'))
    await waitText(id)
    assert.equal(page.url(), root)
    console.log('Keyboard approval and live progress in both languages passed')
  }

  // Stress narrow layouts with long project IDs, paths and examples.
  async function checkLongText() {
    const id=cli('session-start','--project-id','long-project-'+'a'.repeat(90),'--issue','https://invalid.example/'+'x'.repeat(200),'--branch','feature/'+'b'.repeat(108),'--working-tree','/missing/'+'path'.repeat(40))
    await go(root)
    await inspect('long-project')
    await go(sessionUrl(id)+'/delete')
    await inspect('long-confirmation')
    await go(root)
    const sessionId=create('Reader','Find the active link')
    const planFile=dir+'/demo.md'
    writeFileSync(planFile,[
      '# Restore the position in the current book',
      '## Task 1 Preserve link selection with a very long task description '+ 'X'.repeat(120),
      '### Examples','A'.repeat(500),
      '## Task 2 Check the navigation history'
    ].join('\n')+'\n')
    for(const uid of [id,sessionId])session(uid,'plan-import',planFile)
    await go(sessionUrl(id))
    await page.click('#session-details summary')
    await page.click('#task-1 summary')
    await inspect('long-session',{example:true})
    await go(sessionUrl(id)+'/activity?view=commands')
    await inspect('long-commands')
    await go(sessionUrl(id)+'/plan?revision=latest')
    await inspect('long-plan',{example:true})
  }

  // A second page must retain its visible entry during live updates.
  async function checkAnchor() {
    const id=create('Reader','Stay on older activity')
    const planFile=dir+'/plan.md'
    writeFileSync(planFile, '# Read older activity\n## Task 1 Preserve reading position\n')
    session(id,'plan-import',planFile)
    session(id,'plan-approve','--revision','1')
    for(let i=1;i<=46;i++) session(id,'comment-add','Activity '+i)
    const details=sessionUrl(id)
    await go(details+'/activity?size=20&page=2')
    await page.waitForSelector('#prev-page')
    const initial=await page.evaluate(()=>{
      const rows=[...document.querySelectorAll('#timeline article')]
      const anchor=rows[1]
      anchor.scrollIntoView({block:'start',behavior:'instant'})
      const y=anchor.getBoundingClientRect().top
      const base=anchor.id
      const main=document.querySelector('main')
      const range=()=>document.querySelector('.activity-pages span').textContent
      window.observations=[]
      let previous=main
      const observer=new MutationObserver(()=>{
        const now=document.querySelector('main')
        if(previous===now)return
        previous=now
        const row=document.getElementById(base)
        window.observations.push({id:row?.id,y:row?.getBoundingClientRect().top,range:range()})
      })
      observer.observe(document.body,{childList:true})
      return {base,y,rows:rows.length,range:range(),
        smooth:getComputedStyle(document.documentElement).scrollBehavior,top:document.querySelector('#timeline').getBoundingClientRect().top}
    })
    console.log('Initial',initial)
    assert.equal(initial.rows,20)
    assert(initial.top<0 && Math.abs(initial.y)<=1)
    const total=Number(initial.range.split(' of ')[1])
    if (capture) await page.screenshot({path:dir+'/screens/before.png'})
    for(let i=1;i<=5;i++) {
      session(id,'step-start','Step '+i,'--task-id','1')
      await page.waitForFunction(count=>window.observations.some(m=>m.range.endsWith(' of '+count)),{polling:5},total+i)
    }
    await new Promise(resolve=>setTimeout(resolve,800))
    const result=await page.evaluate(id=>({observations:window.observations,settled:document.getElementById(id)?.getBoundingClientRect().top}),initial.base)
    console.log('Updates and settled position',JSON.stringify(result))
    if (capture) await page.screenshot({path:dir+'/screens/after.png'})
    await go(details+'/activity?size=20')
    const before=await page.$eval('#timeline article',el=>el.id)
    session(id,'comment-add','Newest activity')
    await page.waitForFunction(()=>document.querySelector('#timeline article').textContent.includes('Newest activity'))
    const newest=await page.$eval('#timeline article',el=>el.id)
    console.log('Ordinary Timeline',before,newest)
    assert.notEqual(newest,before)
    assert.deepEqual(errors,[])
    assert(result.observations.length>=5)
    assert(result.observations.every(m=>m.id===initial.base))
    assert(result.observations.every(m=>Math.abs(m.y-initial.y)<=1) && Math.abs(result.settled-initial.y)<=1,
      'Older entry drift exceeded one pixel')
  }

  async function checkTestingRound() {
    const id = create('Repeat testing', 'Confirm the corrected source')
    const details = sessionUrl(id)
    const file = join(dir, 'repeat-testing.md')
    writeFileSync(file, '# Verify fixes\n## Checks\n- Build\n## Task 1 Final testing #1\n')
    session(id, 'plan-import', file)
    session(id, 'plan-approve', '--revision', '1')
    session(id, 'task-done', '1')
    const source = {reporter: 'tdd', revision: 1, source_revision: 'base', source_digest: 'A'}
    const check = {...source, name: 'Build', outcome: 'passed',
      started_at: '2026-01-01T10:00:00Z', finished_at: '2026-01-01T10:00:01Z'}
    session(id, 'session-verify', JSON.stringify(check))
    const changes = {...source, reporter: 'reviewer', decision: 'changes_requested', findings: ['Fix focus']}
    const review = JSON.parse(session(id, 'session-review', JSON.stringify(changes), '--json'))
    const batch = {reporter: 'lead', revision: 1, review_id: review.event_id,
      corrections: [{finding: 1, location: 'reader.go', trigger: 'Resize', check: 'Focus'}]}
    session(id, 'correction-add', JSON.stringify(batch))
    session(id, 'correction-check', JSON.stringify({...check, name: 'Focus', source_digest: 'B',
      review_id: review.event_id, finding: 1}))
    const task = JSON.parse(session(id, 'task-add', '--testing-task', '--review-id', String(review.event_id), '--json'))
    const selector = '#task-' + task.task_id
    const badge = '[data-progress="' + task.task_id + '"]'
    const wait = (label, running) => page.waitForFunction((s, state, active) => {
      const el = document.querySelector(s)
      return el?.textContent.startsWith(state) && el.hasAttribute('data-since') === active
    }, {}, badge, label, running)
    const start = () => session(id, 'step-start', task.summary, '--testing-task', String(task.task_id), '--actor', 'tdd')
    const tick = async () => {
      const before = await page.$eval(badge, el => el.textContent)
      await page.waitForFunction((s, text) => document.querySelector(s)?.textContent !== text, {}, badge, before)
    }
    await go(details)
    await wait('Open', false)
    assert.equal(await page.$$eval(selector, rows => rows.length), 1)
    await waitText('[testing] Final testing #2')
    const first = start()
    await wait('Active', true)
    await waitText('tdd · step ' + first)
    await go(details)
    await wait('Active', true)
    await tick()
    await inspect('repeat-active')
    session(id, 'session-verify', JSON.stringify({...check, outcome: 'failed', source_digest: 'B', testing_step_id: Number(first)}))
    session(id, 'step-finish', first, '--outcome', 'failed')
    await wait('Open', false)
    await waitText('tdd · step ' + first + ' failed')
    const retry = start()
    assert.notEqual(first, retry)
    await wait('Active', true)
    await waitText('tdd · step ' + retry)
    await tick()
    session(id, 'session-verify', JSON.stringify({...check, source_digest: 'B', testing_step_id: Number(retry)}))
    session(id, 'step-finish', retry, '--outcome', 'succeeded')
    await wait('Closed', false)
    await waitText('tdd · step ' + retry + ' succeeded')
    await page.$eval(selector, el => { el.open = true })
    assert.match(await page.$eval(selector, el => el.innerText), /failed/)
    const total = await page.$eval(badge, el => el.textContent)
    await go(details)
    await wait('Closed', false)
    assert.equal(await page.$eval(badge, el => el.textContent), total)
    assert.equal(JSON.parse(session(id, 'session-next', '--json')).action, 'review')
    await go(details + '/activity')
    await waitText('Testing step #' + retry)
    await waitText('Final testing #2')
    await go(details + '/plan?revision=latest')
    assert.doesNotMatch(await visibleText(), /Final testing #2/)
    await go(root)
    await deleteFixtures([id])
    console.log('Repeat testing survives refresh, failure, retry and closure')
  }

  // Exercise the review boundary and delivery using separate synthetic sessions.
  async function checkReviews() {
    const id = create('Review', 'Review the approved behavior')
    const details = sessionUrl(id)
    const plan = details + '/plan?revision='
    const file = join(dir, 'review.md')
    writeFileSync(file, '# Review keyboard navigation\n## Task 1 Preserve focus\n')
    session(id, 'plan-import', file)
    await go(plan + 'latest')
    assert(await page.$('#approve-plan'))
    await clickLink('#approve-plan')
    assert.equal(await page.$('#approve-plan'), null)
    session(id, 'task-done', '1')
    session(id, 'task-add', '--review-task', '--summary', 'Full review #1')
    const report = {reporter: 'reviewer', revision: 1, source_revision: 'base', source_digest: 'A'}
    const changes = {...report, decision: 'changes_requested', findings: ['Keep keyboard focus']}
    const decision = JSON.parse(session(id, 'session-review', JSON.stringify(changes), '--json'))
    const check = 'Check focus'
    const batch = {reporter: 'lead', revision: 1, review_id: decision.event_id,
      corrections: [{finding: 1, location: 'reader.go', trigger: 'Resize', check}]}
    session(id, 'correction-add', JSON.stringify(batch))
    session(id, 'task-add', '--review-task', '--summary', 'Restore keyboard focus',
      '--review-id', String(decision.event_id), '--finding', '1')
    await go(details)
    await waitText('[review] Restore keyboard focus')
    await inspect('correction')
    await go(plan + 'latest')
    assert.match(await visibleText(), /Revision 1 · Approval approved/)
    assert.equal(await page.$('#approve-plan'), null)
    assert.equal(JSON.parse(session(id, 'session-next', '--json')).draft, undefined)
    const result = {...report, source_digest: 'B', review_id: decision.event_id, finding: 1,
      name: check, outcome: 'passed', started_at: '2026-01-01T10:00:00Z', finished_at: '2026-01-01T10:00:01Z'}
    session(id, 'correction-check', JSON.stringify(result))
    session(id, 'task-add', '--review-task', '--summary', 'Full review #2')
    const approval = {...report, source_digest: 'B', decision: 'approved', findings: []}
    session(id, 'session-review', JSON.stringify(approval), '--delivery', '/missing/target')
    await go(details)
    const tasks = JSON.parse(session(id, 'task-list', '--json')).tasks
    const [apply, testing] = tasks.slice(-2)
    assert.equal(apply.summary, 'Apply changes')
    assert.equal(testing.summary, 'Destination testing')
    const badge = task => '[data-progress="' + task.task_id + '"]'
    const waitState = (task, state) => page.waitForFunction(
      (selector, label) => document.querySelector(selector)?.textContent.startsWith(label), {}, badge(task), state)
    await waitState(apply, 'Open')
    await waitState(testing, 'Blocked')
    await inspect('delivery-pending')
    for (const [task, actor] of [[apply, 'lead'], [testing, 'tdd']]) {
      const step = session(id, 'step-start', task.summary, '--delivery-task', String(task.task_id), '--actor', actor)
      await waitState(task, 'Active')
      assert(await page.$(badge(task) + '[data-since]'))
      const before = await page.$eval(badge(task), element => element.textContent)
      await page.waitForFunction((selector, text) => document.querySelector(selector).textContent !== text, {}, badge(task), before)
      await inspect('delivery-' + actor)
      session(id, 'step-finish', step, '--outcome', 'succeeded')
      await waitState(task, 'Closed')
    }
    session(id, 'session-finish')
    await waitText('Session finished')
    await inspect('delivery-complete')
    console.log('Clear correction, timed transfer, destination testing and completion passed')

    const choice = create('Choice', 'Choose Escape behavior')
    session(choice, 'plan-import', file)
    session(choice, 'plan-approve', '--revision', '1')
    session(choice, 'task-done', '1')
    session(choice, 'session-review', JSON.stringify({...changes, findings: ['Conflicting Escape behavior']}))
    session(choice, 'session-pause', '--reason', 'Choose the behavior of Escape')
    session(choice, 'plan-edit', '--description', 'Clear the selection and leave the panel open. Closing the panel would preserve the selection.')
    assert.equal(JSON.parse(session(choice, 'plan-validate', '--json')).status, 'ready')
    await go(sessionUrl(choice) + '/plan?revision=latest')
    assert(await page.$('#approve-plan'))
    assert.match(await visibleText(), /Revision 2 · Approval pending/)
    await inspect('ambiguous-draft')
    await go(sessionUrl(choice) + '/plan?revision=1')
    assert.equal(await page.$('#approve-plan'), null)
    console.log('Only the pending draft offers approval')
  }

  async function deleteFixtures(ids) {
    for (const id of ids) {
      await clickLink('a[href="/dashboard/session/'+id+'/delete"]')
      await clickLink('form[method="post"] button')
    }
  }

  async function checkQuestionForm() {
    const id=create('Questions','Settings storage')
    async function waitForDecision(revision, answers) {
      const flags = ['plan-wait','--session-id',id,'--revision',String(revision),'--json']
      if (answers) flags.push('--answers')
      const child=spawn(binary,flags)
      let stdout='', stderr=''
      child.stdout.on('data',data=>{ stdout+=data })
      child.stderr.on('data',data=>{ stderr+=data })
      const done=new Promise(resolve=>child.once('close',code=>resolve(code)))
      const deadline=Date.now()+5000
      while (!JSON.parse(session(id,'session-history','--commands','--json')).commands.rows.some(row=>row.command==='plan-wait' && row.outcome==='running')) {
        assert(Date.now()<deadline && child.exitCode===null,'Waiter did not start')
        await new Promise(resolve=>setTimeout(resolve,25))
      }
      assert.equal(stdout,'')
      return async ()=>{
        assert.equal(await done,0,stderr)
        assert.equal(stderr,'')
        return JSON.parse(stdout)
      }
    }
    const plan=sessionUrl(id)+'/plan?revision='
    const path=join(dir,'questions.md')
    writeFileSync(path,'# Settings\nChoose storage before migrating.\n## Question 1 Where should settings live?\n- [recommended] SQLite\n- JSON file\n## Question 7 Move existing data?\n- Yes\n- No\n')
    session(id,'plan-import',path)
    await go(plan+'latest')
    assert.equal(await page.$('#approve-plan'),null)
    assert.equal(await page.$$eval('input:checked',els=>els.length),0)
    assert(await page.$eval('#submit-answers',el=>el.disabled))
    await inspect('questions')
    assert(await page.$eval('#plan-answers',form=>form.querySelector('h1').offsetTop<form.querySelector('fieldset').offsetTop && form.querySelector('pre').offsetTop<form.querySelector('fieldset').offsetTop))
    const firstWait=await waitForDecision(1,true)
    await page.focus('#select-recommended')
    await page.keyboard.press('Enter')
    assert.equal(await page.$$eval('input:checked',els=>els.length),1)
    await page.focus('input[name="question-1"]:checked')
    await page.keyboard.press('Tab')
    assert(await page.$eval('input[name="question-1"][value="1"]',el=>el.checked))
    assert.equal(await page.$eval('#other-1',el=>el===document.activeElement),true)
    await page.click('#other-7')
    await page.keyboard.type('   ')
    assert(await page.$eval('#submit-answers',el=>el.disabled))
    await page.keyboard.press('Backspace')
    await page.keyboard.press('Backspace')
    await page.keyboard.press('Backspace')
    assert(await page.$eval('#submit-answers',el=>el.disabled))
    await page.keyboard.type('Custom settings')
    assert(await page.$eval('#submit-answers',el=>!el.disabled))
    if(!quick) {
      await page.click('#russian')
      await page.waitForFunction(()=>document.querySelector('#russian').getAttribute('aria-pressed')==='true',{timeout:55000})
      assert.match(await page.$eval('legend',el=>el.textContent),/[а-яё]/i)
      assert.equal(await value('#other-7'),'Custom settings')
      await inspect('translated-questions')
    }
    await page.evaluate(()=>{
      const send=window.fetch
      window.answerPosts=0
      window.fetch=async (url,options)=>{
        if (!url.includes('/plan/answers?')) return send(url,options)
        window.answerPosts++
        if (window.answerPosts===1) return new Response('',{status:503})
        return send(url,options)
      }
    })
    const stale=await browser.newPage()
    await stale.goto(plan+'1',{waitUntil:'domcontentloaded'})
    await stale.click('#select-recommended')
    await stale.click('input[name="question-7"][value="1"]')
    await page.bringToFront()
    await page.click('#submit-answers')
    await page.waitForFunction(()=>!document.querySelector('#submit-answers').disabled)
    assert.equal(await value('#other-7'),'Custom settings')
    await page.focus('#submit-answers')
    await navigate(()=>page.keyboard.press('Enter'))
    await waitText('Answers submitted')
    assert.equal(page.url(),plan+'1')
    assert.equal(await page.$('#submit-answers'),null)
    const result=await firstWait()
    assert.deepEqual(result,{session_id:id,revision:1,decision:'answered',answers:[{question_id:1,option_id:1,label:'SQLite'},{question_id:7,text:'Custom settings'}]})
    console.log('Question round 1',JSON.stringify(result))
    await stale.click('#submit-answers')
    await stale.waitForFunction(()=>document.querySelector('#answers-status').textContent.includes('changed'))
    assert(await stale.$eval('#submit-answers',el=>el.disabled))
    await stale.close()
    await go(plan+'1')
    await waitText('Custom settings')
    writeFileSync(path,'# Settings\n## Question 2 Migrate existing data?\n- Yes\n- [recommended] No\n')
    session(id,'plan-import',path)
    await go(plan+'latest')
    await page.click('#select-recommended')
    const secondWait=await waitForDecision(2,true)
    await navigate(()=>page.click('#submit-answers'))
    await waitText('Answers submitted')
    const again=await secondWait()
    assert.deepEqual(again.answers,[{question_id:2,option_id:2,label:'No'}])
    console.log('Question round 2',JSON.stringify(again))
    await go(plan+'1')
    await waitText('Custom settings')
    writeFileSync(path,'# Settings\n## Task 1 Save\n')
    session(id,'plan-import',path)
    await go(plan+'latest')
    assert(await page.$('#approve-plan'))
    assert.equal(await page.$('#submit-answers'),null)
    assert.equal(JSON.parse(session(id,'session-next','--json')).action,'approve')
    const approvalWait=await waitForDecision(3,false)
    await navigate(()=>page.click('#approve-plan'))
    await waitText('Approval approved')
    assert.equal(await page.$('#approve-plan'),null)
    assert.equal((await approvalWait()).decision,'approved')
    assert.equal(JSON.parse(session(id,'session-next','--json')).action,'start')
    console.log('Question history retained and explicit approval released revision 3')
    await go(root)
    await deleteFixtures([id])
    assert.equal(JSON.parse(cli("session-list","--project-id","Questions","--json")).length,0)
  }

  async function checkMixedQuestions() {
    const file=join(dir,'mixed.md')
    const questions=join(dir,'mixed-questions.md')
    writeFileSync(file,'# Plan\n## Task 1 First\n')
    writeFileSync(questions,'# Plan\n## Question 1 Where?\n- [recommended] Local\n- Remote\n')
    const ready=create('Mixed','Ready')
    const round=create('Mixed','Round')
    session(ready,'plan-import',file)
    session(round,'plan-import',questions)
    await go(root)
    const row=id=>'[data-session-id="'+id+'"]'
    const stage=async (tab,selector,label)=>tab.waitForFunction((s,t)=>document.querySelector(s)?.textContent===t,{},selector,label)
    await stage(page,row(round)+' .session-stage .badge','Wait answers')
    const link='#questions-'+round
    assert(await page.$eval(link,el=>el.title && el.title===el.getAttribute('aria-label') && el.href.endsWith('/plan?revision=1')))
    assert.equal(await page.$(row(round)+' [data-approval]'),null)
    await page.click('#select-'+ready)
    await page.click('#select-'+round)
    await page.click('#approve-selected')
    await waitText('1 approved, 1 skipped')
    assert.equal(JSON.parse(session(round,'session-next','--json')).action,'answer')
    const overview=await browser.newPage()
    await overview.goto(sessionUrl(round),{waitUntil:'domcontentloaded'})
    await stage(overview,'main .bg-purple-lt','Wait answers')
    await page.bringToFront()
    await page.focus(link)
    session(round,'comment-add','Live reorder')
    await page.waitForFunction(id=>document.getElementById('select-'+id).closest('[data-project]').querySelector('[data-session-id]').dataset.sessionId===id,{},round)
    assert(await page.$eval(link,el=>el===document.activeElement))
    assert(await page.$eval('#select-'+round,el=>el.checked))
    await navigate(()=>page.keyboard.press('Enter'))
    assert.equal(page.url(),sessionUrl(round)+'/plan?revision=1')
    await page.click('#select-recommended')
    await navigate(()=>page.click('#submit-answers'))
    await stage(overview,'main .bg-blue-lt','Answers submitted')
    await go(root)
    await stage(page,row(round)+' .session-stage .badge','Answers submitted')
    session(round,'plan-import',questions)
    await stage(overview,'main .bg-purple-lt','Wait answers')
    await stage(page,row(round)+' .session-stage .badge','Wait answers')
    await page.focus(link)
    session(round,'plan-import',file)
    await page.waitForSelector('#approve-'+round+'[data-revision="3"]')
    const sessionLink=row(round)+' a[href="/dashboard/session/'+round+'"]'
    assert(await page.$eval(sessionLink,el=>el===document.activeElement))
    await navigate(()=>page.keyboard.press('Enter'))
    assert.equal(page.url(),sessionUrl(round))
    await go(root)
    await page.focus('#approve-'+round)
    session(round,'plan-import',questions)
    await page.waitForSelector(link+'[href$="revision=4"]')
    assert(await page.$eval(link,el=>el===document.activeElement))
    await navigate(()=>page.keyboard.press('Enter'))
    assert.equal(page.url(),sessionUrl(round)+'/plan?revision=4')
    await overview.close()
    await go(root)
    const next=create('Mixed','Queued')
    const first=create('Mixed','First')
    session(next,'plan-import',file)
    session(first,'plan-import',file)
    await page.waitForSelector('#approve-'+first+'[data-approval]')
    await page.click('#select-'+first)
    await page.click('#select-'+next)
    await page.evaluate(()=>{
      const send=window.fetch
      window.posts=[]
      window.fetch=async (url,options)=>{
        if(options?.method==='POST') {
          window.posts.push(url)
          if (window.posts.length===1) await new Promise(resolve=>{window.releaseFirst=resolve})
        }
        return send(url,options)
      }
    })
    await page.click('#approve-selected')
    await page.waitForFunction(()=>!!window.releaseFirst)
    session(next,'plan-import',questions)
    await page.waitForSelector('#questions-'+next)
    await page.evaluate(()=>window.releaseFirst())
    await waitText('1 approved, 1 skipped')
    assert.deepEqual(await page.evaluate(()=>window.posts),['/dashboard/session/'+first+'/plan/approve?revision=1'])
    assert.equal(JSON.parse(session(next,'session-next','--json')).action,'answer')
    console.log('Mixed question and approval stages, keyboard focus and live queue replacement passed')
    await deleteFixtures([round,ready,first,next])
    assert.equal(JSON.parse(cli("session-list","--project-id","Mixed","--json")).length,0)
  }

  async function checkStatistics() {
    const id=create("Statistics","Check retry history")
    const url=sessionUrl(id)
    const enter=async selector=>{
      await page.focus(selector)
      await navigate(()=>page.keyboard.press("Enter"))
    }
    await go(url)
    await enter("#statistics-link")
    assert.equal(page.url(),url+"/stats")
    assert.equal(await page.$eval("#stats-active",el=>el.textContent),"unknown")
    assert.match(await page.$eval("#reported-usage summary", el => el.textContent), /Unknown/)
    const empty = JSON.parse(session(id, "session-stats", "--json"))
    assert.equal("usage" in empty, false)
    await enter("#stats-session")
    const file=join(dir,"stats.md")
    writeFileSync(file,"# Statistics\n## Task 1 First\n")
    session(id,"plan-import",file)
    session(id,"plan-approve","--revision","1")
    session(id,"task-start","1","--actor","Ada")
    const usage = {actor:"tdd", worker_id:"stats-worker", revision:1, task_id:1, observed_at:"2026-01-02T10:00:00Z"}
    const addUsage = sample => session(id, "usage-add", JSON.stringify({...usage, ...sample}))
    addUsage({sample_id:"first", input_tokens:386008, cached_input_tokens:13184, output_tokens:37})
    const second = {sample_id:"second", input_tokens:1000, cached_input_tokens:900, output_tokens:10}
    addUsage(second)
    addUsage(second)
    const report={revision:1,reporter:"Tester",name:"Smoke",started_at:"2026-01-01T10:00:00Z",finished_at:"2026-01-01T10:00:02Z",source_revision:"base",source_digest:"a".repeat(220),notes:"PRIVATE evidence"}
    session(id,"task-check","1",JSON.stringify({...report,outcome:"failed"}))
    for(let i=0;i<50;i++) session(id,"task-check","1",JSON.stringify({...report,outcome:"passed"}))
    const calls=()=>JSON.parse(session(id,"session-history","--commands","--json")).commands.work.count
    const before=calls()
    await go(url)
    await enter("#statistics-link")
    assert(Number(await page.$eval("#stats-active",el=>el.dataset.us))>=2000000)
    assert.match(await visibleText(),/Observed/)
    await page.focus("#reported-usage summary")
    await page.keyboard.press("Enter")
    const totals = await page.$eval("#reported-usage", el => el.innerText)
    for (const part of ["2 requests", "Input 387008", "Cached 14084", "Uncached 372924", "Output 47"]) {
      assert(totals.includes(part), part)
    }
    const timestamps=await page.$$eval("main time",items=>items.map(t=>[t.innerText,t.dateTime,t.title]))
    assert(timestamps.length>1)
    for (const [label,iso,title] of timestamps) {
      assert.match(label,/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/)
      assert.equal(title,iso)
    }
    assert.equal(await page.$("script[src$='/index.js']"),null)
    assert.match(await visibleText(),/truncated/)
    assert.doesNotMatch(await visibleText(),/PRIVATE/)
    await inspect("statistics")
    await enter("#stage-focused_checks")
    assert.match(await visibleText(),/failed/)
    assert.match(await visibleText(),/Retry of/)
    const event=await page.$eval("article a[href*='/activity?at=']",a=>a.href)
    await go(event)
    assert(await page.$(new URL(event).hash))
    await go(url+"/stats?stage=focused_checks")
    assert.match(await visibleText(),/passed/)
    await inspect("statistics-checks")
    await enter("#stats-next")
    assert.equal(page.url(),url+"/stats?stage=focused_checks&page=2")
    assert.match(await visibleText(),/Page 2/)
    await page.focus("#stats-prev")
    await page.reload({waitUntil:"domcontentloaded"})
    assert.equal(page.url(),url+"/stats?stage=focused_checks&page=2")
    assert(await page.$eval("#stage-focused_checks", el => el.getAttribute("aria-current") === "page"))
    assert(await page.evaluate(() => ["stats-prev", "stats-session"].includes(document.activeElement.id)), "Refresh needs a keyboard fallback")
    await enter("#stats-prev")
    await enter("#stats-session")
    assert.equal(page.url(),url)
    assert.equal(calls(),before)
    session(id,"task-done","1")
    session(id,"session-review",JSON.stringify({revision:1,reporter:"Lin",decision:"approved",findings:[]}))
    session(id,"session-finish")
    const expected=JSON.parse(session(id,"session-stats","--json"))
    assert.deepEqual(expected.usage, JSON.parse(session(id,"usage-summary","--json")).usage)
    assert.equal(expected.usage.totals.requests, 2)
    await go(url+"/stats")
    const frozen=()=>page.$eval("#stats-active",el=>Number(el.dataset.us))
    assert.equal(await frozen(),expected.active_us)
    assert.equal(await page.$eval("#stats-wall",el=>Number(el.dataset.us)),expected.wall_us)
    await page.reload({waitUntil:"domcontentloaded"})
    assert.equal(await frozen(),expected.active_us)
    assert.match(await visibleText(),/partial/)
    assert.equal(await page.$eval("#stats-active",el=>el.dataset.us),String(expected.active_us))
    await go(root)
    await deleteFixtures([id])
    assert.match(await visibleText(),/wip session-start/)
  }

  async function checkUsage() {
    const id = create("Usage", "Review measured requests")
    const file = join(dir, "usage.md")
    writeFileSync(file, "# Usage\n## Task 6 Work\n")
    session(id, "plan-import", file)
    session(id, "plan-approve", "--revision", "1")
    const step = Number(session(id, "step-start", "Work", "--task-id", "6"))
    await go(sessionUrl(id))
    const panel = "#reported-usage"
    const summary = panel + " summary"
    const panelText = () => page.$eval(panel, el => el.innerText)
    await page.focus(summary)
    await page.keyboard.press("Enter")
    assert.match(await panelText(), /Unknown/)
    const base = {actor:"tdd", worker_id:"worker-a", revision:1, observed_at:"2026-01-02T10:00:00Z"}
    const add = report => session(id, "usage-add", JSON.stringify({...base, ...report}))
    add({sample_id:"request-42", task_id:6, step_id:step, input_tokens:386008, cached_input_tokens:13184, output_tokens:37})
    add({sample_id:"second", worker_id:"worker-b", actor:"review", stage:"independent_review", input_tokens:1000, cached_input_tokens:900, output_tokens:10})
    await waitText("387008")
    assert(await page.$eval(summary, el => el === document.activeElement && el.parentElement.open))
    const {usage} = JSON.parse(session(id, "usage-summary", "--json"))
    const list = JSON.parse(session(id, "usage-list", "--json"))
    assert.deepEqual(list.totals, usage.totals)
    assert.equal(list.samples.length, 2)
    assert.equal(usage.peak.input_tokens, 386008)
    for (const part of ["Input 387008", "Output 47", "Cached 14084", "Uncached 372924", "Cache share 3.64%", "worker-a / request-42", "372824", "worker-b", "independent_review"]) {
      assert((await panelText()).includes(part), part)
    }
    await inspect("reported-usage")
    add({sample_id:"gap", worker_id:"worker-c", reason:"excluded_worker"})
    await waitText("excluded_worker")
    assert.match(await panelText(), /partial/)
    session(id, "step-finish", String(step), "--outcome", "succeeded")
    session(id, "task-done", "6")
    session(id, "session-review", JSON.stringify({reporter:"review",revision:1,decision:"approved",findings:[]}))
    session(id, "session-finish")
    await go(sessionUrl(id))
    await page.click(summary)
    assert.match(await panelText(), /2 of 2 requests/)
    assert.match(await panelText(), /excluded_worker/)
    await clickLink("#activity-link")
    await clickLink('a[href="/dashboard/session/'+id+'"]')
    await page.click("#session-details summary")
    await deleteFixtures([id])
  }

  async function scenario(name, run) {
    const start = performance.now()
    try {
      await run()
    } finally {
      console.log("Scenario", name, (performance.now()-start).toFixed(0)+" ms")
    }
  }

  if (!selected) await scenario("reported-usage", checkUsage)
  if (selected !== "timers") {
    await scenario("approval-focus", checkLiveDecisionFocus)
    await scenario("approval-queue", checkQueuedApproval)
    await scenario("approval", checkProjectApproval)
    await scenario("questions", checkQuestionForm)
    await scenario("mixed-questions", checkMixedQuestions)
  }
  if (selected !== "approval") await scenario("statistics",checkStatistics)
  if (quick && selected !== "approval") {
    await scenario("timers", async () => {
      const id = create("Timers", "Measure active work")
      const file = join(dir, "timers.md")
      writeFileSync(file, "# Timers\n## Task 1 First\n")
      session(id, "plan-import", file)
      session(id, "plan-approve", "--revision", "1")
      await go(root)
      await inspect("timers")
      await checkSessionClock(id)
    })
  }
  if (!quick) {
    await scenario("projects-and-translation", checkProjects)
    await scenario("translated-keyboard", checkKeyboard)
    await scenario("long-text", checkLongText)
    await scenario("activity-anchor", checkAnchor)
    await scenario("reviews", checkReviews)
  }
  if (selected !== 'approval') await scenario('repeat-testing', checkTestingRound)
  await go(root)
  const before = await visibleText()
  cli('server-stop')
  await waitText('Disconnected')
  assert.equal(await page.$eval('[role="status"]',el=>el.classList.contains('bg-green-lt')),false)
  assert.equal(await visibleText(),before.replace("Live","Disconnected"))
  console.log('Disconnected state retains previous data and clears live appearance')
  assert.deepEqual(errors, [])
  console.log('PASS isolated Firefox dashboard')
} catch(e) {
  if(page) {
    console.error('At',page.url(),await page.evaluate(()=>document.body.innerText.slice(0,600)).catch(()=>''))
    await page.screenshot({path:dir+'/screens/error.png'}).catch(()=>{})
  }
  throw e
} finally {
  try {
    await browser?.close()
  } finally {
    if (JSON.parse(cli('server-state', '--json')).state === 'running') cli('server-stop')
    assert.equal(cli('server-state'), 'stopped')
  }
}
