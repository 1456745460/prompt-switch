import { landscape } from './landscape.js'

const $ = (id) => document.getElementById(id)
const call = (method, ...args) => window.wails.Call.ByName('main.Desktop.' + method, ...args)
const agents = ['Pi', 'OMP', 'Codex', 'Grok', 'Claude Code', 'Gemini CLI', 'OpenCode']
const tabs = ['append', 'system', 'skills']
const risk = '系统覆盖会替换 Agent 的基础提示词，可能改变工具使用和编码行为。'
const selections = {}
let state,
  current,
  catalog = [],
  detail,
  origin,
  timer
let kind = 'append',
  agentKind = 'append',
  agent = 'Pi'
let original = '',
  draft = '',
  editing = false,
  dirty = false,
  missing = false
let enabled = new Set()
let update = {}
const githubURL = () => $('githubURL').value.trim()
let working = false
const isSkill = () => kind === 'skills'
const templates = () => state.Templates.filter((t) => t.Kind === kind)
const find = (id) => state.Templates.find((t) => t.Id === id)
const connected = (tab) => state.Bindings.filter((b) => b.Kind === tab).map((b) => b.Name)
const key = () => (state.Platform === 'darwin' ? '⌘' : 'Ctrl+')
const el = (tag, text = '', className = '') => {
  const node = document.createElement(tag)
  node.textContent = text
  node.className = className
  return node
}
function notify(text) {
  clearTimeout(timer)
  $('toast').textContent = text
  timer = setTimeout(() => ($('toast').textContent = ''), 2400)
}
function ask(title, message, options = ['确定'], value, menu = false) {
  const box = $('box')
  $('question').textContent = title
  $('message').textContent = message
  $('name').hidden = value === undefined
  $('name').value = value ?? ''
  $('name').autofocus = value !== undefined
  $('choices').classList.toggle('options', menu)
  $('choices').replaceChildren()
  const choices = menu ? [...options, '取消'] : ['取消', ...options]
  for (const label of choices) {
    const button = el('button', label)
    button.value = label
    if (label === '取消') button.autofocus = value === undefined
    if (/删除|放弃|解除/.test(label)) button.className = 'danger'
    else if (label === options.at(-1) && !menu) button.className = 'primary'
    $('choices').append(button)
  }
  box.returnValue = ''
  box.showModal()
  if (value !== undefined) $('name').select()
  return new Promise((resolve) => {
    box.onclose = () =>
      resolve(
        !box.returnValue || box.returnValue === '取消'
          ? null
          : value === undefined
            ? box.returnValue
            : $('name').value.trim(),
      )
  })
}
$('name').onkeydown = (event) => {
  if (event.key === 'Enter' && !event.isComposing) {
    event.preventDefault()
    $('box').close('确定')
  }
}
async function run(operation) {
  if (working || $('box').open) return
  working = true
  const wait = setTimeout(() => (document.body.style.cursor = 'progress'), 180)
  try {
    await operation()
  } catch (error) {
    await ask('操作未完成', error.message || String(error), ['关闭'])
  } finally {
    working = false
    clearTimeout(wait)
    document.body.style.cursor = ''
  }
}
function click(id, fn) {
  $(id).onclick = () => run(fn)
}
function button(label, fn, cls = '') {
  const node = el('button', label, cls)
  node.onclick = () => run(fn)
  return node
}
async function promptOp(Op, fields = {}) {
  const result = await call('Prompts', {
    Op,
    Kind: isSkill() ? 'append' : kind,
    Revision: state?.Revision,
    ...fields,
  })
  state = result
  return result
}
function preview(text) {
  const target = $('preview')
  const fragment = document.createDocumentFragment()
  if (isSkill()) {
    const front = text.match(/^\uFEFF?---\r?\n([\s\S]*?)\r?\n---(?:\r?\n|$)/)
    if (front) {
      const metadata = el('div', '', 'meta')
      for (const line of front[1].split(/\r?\n/)) {
        if (line.startsWith('name:') && line.slice(5).trim() === detail?.name) continue
        const row = el('div')
        const match = line.match(/^([\w-]+):\s*/)
        if (match) row.append(el('strong', match[1] === 'description' ? '用途　' : match[1] + '　'))
        row.append(line.slice(match?.[0].length || 0))
        metadata.append(row)
      }
      if (metadata.childElementCount) fragment.append(metadata)
      text = text.slice(front[0].length).trimStart()
    }
  }
  let code = false
  for (const line of text.replace(/^\uFEFF/, '').split(/\r?\n/)) {
    if (line.startsWith('```')) {
      code = !code
      continue
    }
    const heading = !code && line.match(/^(#{1,3})\s+/)
    const row = el(heading ? (heading[1].length === 1 ? 'h2' : 'h3') : 'div')
    if (code) row.append(el('code', line || ' '))
    else {
      const body = line.slice(heading ? heading[0].length : 0).replace(/^([-*]) /, '•  ')
      for (const piece of body.split(/(\*\*[^*]+\*\*|`[^`]+`|\*[^*]+\*)/)) {
        if (piece.length > 4 && piece.startsWith('**') && piece.endsWith('**'))
          row.append(el('strong', piece.slice(2, -2)))
        else if (piece.length > 2 && piece.startsWith('`') && piece.endsWith('`'))
          row.append(el('code', piece.slice(1, -1)))
        else if (piece.length > 2 && piece.startsWith('*') && piece.endsWith('*'))
          row.append(el('em', piece.slice(1, -1)))
        else row.append(piece)
      }
    }
    if (!line) row.append(el('br'))
    fragment.append(row)
  }
  target.replaceChildren(fragment)
  target.scrollTop = 0
}
function renderEditor() {
  $('editor').hidden = !editing
  $('preview').hidden = editing
  $('edit').textContent = editing ? '阅读' : '编辑'
  $('edit').disabled = missing || (isSkill() && (!detail?.managed || origin?.origin !== '共享库'))
  if (editing) {
    $('editor').value = draft.replace(/^\uFEFF/, '')
    $('editor').focus()
    $('preview').replaceChildren()
  } else preview(missing ? '无法读取文件，请检查所在目录或重新扫描。' : draft)
  updateButtons()
}
function updateButtons() {
  const scopeChanged =
    isSkill() &&
    detail &&
    (enabled.size !== detail.enabled.length || detail.enabled.some((a) => !enabled.has(a)))
  const urlChanged = detail && githubURL() !== detail.githubURL
  const changed = draft !== original || Boolean(scopeChanged || urlChanged)
  if (dirty !== changed) {
    dirty = changed
    call('Dirty', dirty)
  }
  $('size').textContent = (isSkill() ? 'SKILL.md' : 'Markdown') + '  ·  ' + draft.length + ' 字符'
  $('dirty').textContent = dirty ? '未保存' : isSkill() && !detail?.managed ? '本机原件' : '已保存'
  $('save').textContent = '保存  ' + key() + 'S'
  $('save').disabled = !dirty || missing
  $('save').classList.toggle('primary', dirty)
  $('save').hidden = isSkill()
  const active = current && state.Active[kind] === current.Id
  $('activate').classList.toggle('primary', !active)
  if (isSkill()) {
    if (detail) renderUpdate()
    $('range').textContent = enabled.size + ' / 7'
    const repair = detail?.issues.length > 0
    $('activate').textContent = !detail?.managed ? '接管并应用' : repair ? '修复并应用' : '保存并应用'
    $('activate').disabled = !origin?.group || (!dirty && detail.managed && !repair)
  } else {
    $('activate').textContent = active ? '停用模板' : dirty ? '保存并启用' : '启用模板'
    $('activate').disabled = missing && !active
  }
}
$('editor').oninput = () => {
  draft = $('editor').value
  if (original.includes('\r\n')) draft = draft.replaceAll('\n', '\r\n')
  if (original.startsWith('\uFEFF')) draft = '\uFEFF' + draft
  updateButtons()
}
function renderList() {
  const skill = isSkill()
  const list = $('list')
  const needle = $('filter').value.trim().toLowerCase()
  const entries = skill ? catalog.filter((s) => s.name.toLowerCase().includes(needle)) : templates()
  $('count').textContent = entries.length
  $('library').textContent = skill ? 'Skill 库' : '模板库'
  $('manage').textContent =
    '管理 Agent　·　' + new Set(state.Bindings.map((b) => b.Name)).size + ' 个已接入'
  $('import').textContent = skill ? '导入文件夹' : '导入 Markdown'
  $('filter').hidden = $('rescan').hidden = !skill
  list.replaceChildren()
  for (const item of entries) {
    const id = skill ? item.name : item.Id
    const name = skill ? item.name : item.Name
    const row = button(
      '',
      async () => {
        if (id !== selections[kind] && (await leave())) await select(kind, id)
      },
      'entry',
    )
    row.setAttribute('aria-current', String(id === selections[kind]))
    row.dataset.id = id
    row.append(el('span', skill ? '◇' : '☰', 'glyph'))
    const caption = el('span', name, 'caption')
    row.append(caption)
    if (skill) {
      const label = item.issues.length
        ? '需检查'
        : item.managed
          ? '已托管'
          : item.sources.includes('公共目录')
            ? '含公共目录'
            : '待接管'
      caption.append(el('small', label + ' · ' + item.enabled.length + ' 个直接入口'))
      if (item.issues.length) row.append(el('span', '!', 'warning'))
      else if (item.managed && item.enabled.length) row.append(el('span', '', 'dot'))
    } else {
      if (state.Defaults[kind] === id) row.append(el('span', '★', 'star'))
      if (state.Active[kind] === id) row.append(el('span', '', 'dot'))
      row.title = '拖动排序，或按 Alt + ↑ / ↓ 移动'
      row.draggable = true
      row.ondragstart = (e) => e.dataTransfer.setData('text/plain', id)
      row.ondragover = (e) => {
        e.preventDefault()
        row.classList.add('drop')
      }
      row.ondragleave = () => row.classList.remove('drop')
      row.ondrop = (e) => {
        e.preventDefault()
        row.classList.remove('drop')
        const source = e.dataTransfer.getData('text/plain')
        run(() => reorder(source, id))
      }
      row.onkeydown = (e) => {
        if (!e.altKey || !['ArrowUp', 'ArrowDown'].includes(e.key)) return
        e.preventDefault()
        const target = e.key === 'ArrowUp' ? row.previousElementSibling : row.nextElementSibling
        if (target) run(() => reorder(id, target.dataset.id))
      }
      row.oncontextmenu = (e) => {
        e.preventDefault()
        run(() => templateActions(item))
      }
    }
    list.append(row)
  }
  if (!entries.length) list.append(el('p', needle ? '没有匹配的 Skill' : '暂无 Skill'))
}
async function reorder(Id, Target) {
  if (!find(Id) || Id === Target) return
  await promptOp('move', { Id, Target })
  renderList()
  const index = templates().findIndex((t) => t.Id === Id)
  $('list').children[index].focus()
  notify(find(Id).Name + ' 已移至第 ' + (index + 1) + ' 位')
}
function header() {
  for (const tab of tabs) $(tab).setAttribute('aria-pressed', String(tab === kind))
  $('summary').hidden = $('hint').hidden = isSkill()
  $('distribution').hidden = !isSkill() || !detail
  $('empty').hidden = !isSkill() || !!detail
  $('empty').textContent = '新建 Skill，或导入包含 SKILL.md 的文件夹'
  document.querySelector('article').hidden = isSkill() && !detail
  $('stop').disabled = !Object.keys(state.Active).length
  $('title').textContent = isSkill() ? detail?.name || '' : current.Name
  $('title').title = $('title').textContent
  if (isSkill()) return
  const live = find(state.Active[kind])
  const count = connected(kind).length
  $('status').textContent =
    (live ? (count ? '已启用' : '仅本地') : '已停用') + '　·　' + count + ' 个 Agent 接入'
  $('status').classList.toggle('live', !!live)
  $('live').textContent =
    live?.Name || (!count ? '沿用 Agent 原有配置' : kind === 'system' ? '使用内置提示词' : '不追加提示词')
  $('scope').textContent = live && count ? '停用当前模板' : count ? '管理接入范围 ↗' : '接入 Agent ↗'
  const warning = kind === 'append' && state.Active.system
  $('hint').textContent = warning
    ? '系统覆盖已开启。'
    : kind === 'system'
      ? risk
      : '保留 Agent 内置提示词，追加个人规则。'
  $('hint').classList.toggle('warning', !!warning || kind === 'system')
  if (warning) $('hint').append(button('查看覆盖', () => switchTo('system')))
  landscape(!!live)
}
async function select(tab, id, edit = false, loaded) {
  let text = '',
    failed = false
  if (tab === 'skills') {
    const next = loaded || (id ? (await call('Skills', { Op: 'detail', Name: id })).detail : null)
    detail = next
    const updated = update.installing && next?.installed === update.revision
    update = updated ? { revision: next.installed, local: next.installed } : {}
    $('githubURL').value = detail?.githubURL || ''
    $('githubURL').setAttribute('aria-invalid', 'false')
    enabled = new Set(next?.enabled || [])
    origin = next?.versions.find((v) => v.group) || next?.versions[0]
    text = origin?.body || ''
    failed = !origin?.group
  } else {
    id ||= selections[tab] || state.Active[tab] || state.Defaults[tab]
    if (!find(id)) id = state.Defaults[tab]
    try {
      text = (await promptOp('read', { Kind: tab, Id: id, Revision: '' })).Body
    } catch {
      failed = true
    }
    current = find(id)
    detail = origin = null
  }
  kind = tab
  selections[kind] = id
  original = draft = text
  missing = failed
  editing = edit && !failed
  header()
  renderList()
  renderEditor()
  if (detail) {
    renderSkills()
    if (detail.githubURL && !detail.issues.length && !update.revision) checkUpdate()
  }
}
async function leave() {
  if (!dirty) return true
  const answer = await ask('保存当前修改？', '', ['放弃修改', '保存'])
  if (!answer) return false
  if (answer === '保存') return save()
  draft = original
  if (detail) {
    enabled = new Set(detail.enabled)
    $('githubURL').value = detail.githubURL
    $('githubURL').setAttribute('aria-invalid', 'false')
    renderSkills()
  }
  renderEditor()
  return true
}
async function switchTo(tab) {
  if (tab === kind || !(await leave())) return
  if (tab === 'skills') await scan()
  else await select(tab)
}
async function save() {
  if (isSkill()) return applySkill()
  if (!dirty) return true
  await promptOp('save', { Id: current.Id, Body: draft, Original: original })
  original = draft
  updateButtons()
  notify('已保存 · Agent 重新加载后生效')
  return true
}
async function activate(tab, id) {
  if (state.Active[tab] === id) return
  const names = connected(tab)
  if (id && !names.length) {
    const choice = await ask('还没有 Agent 接入此分类', '可先启用本地模板，稍后接入 Agent。', [
      '管理 Agent',
      '仅切换本地',
    ])
    if (choice === '管理 Agent') return manage(tab)
    if (!choice) return
  }
  if (
    id &&
    tab === 'system' &&
    !(await ask(
      '用「' + find(id).Name + '」覆盖系统提示词？',
      risk + '\n\n' + (names.join('、') || '仅本地'),
      ['确认覆盖'],
    ))
  )
    return
  if (!isSkill() && id === current.Id && !(await save())) return
  await promptOp('activate', { Kind: tab, Id: id, Approved: true })
  header()
  renderList()
  updateButtons()
  notify(id ? '已启用 · 新会话或重新加载后生效' : '已停用')
}
async function stop() {
  await promptOp('stop')
  header()
  renderList()
  updateButtons()
  notify('已停用两类提示词')
}
async function add(text = '', suggestion = '', tab = kind) {
  if (!(await leave())) return
  const name = await ask(
    tab === 'skills' ? '新建 Skill' : '新建模板',
    tab === 'skills' ? '输入目录名，例如 code-review' : '',
    ['确定'],
    suggestion,
  )
  if (name === null) return
  if (tab === 'skills') return skillResult(await call('Skills', { Op: 'create', Name: name }), true)
  const result = await promptOp('add', { Kind: tab, Name: name, Body: text })
  await select(tab, result.Selected, !text)
}
async function templateActions(t) {
  const options = ['重命名', '创建副本', '设为默认', '显示模板文件', '查看历史文件', '从磁盘重新载入']
  if (templates().length > 1 && t.Id !== state.Active[kind]) options.push('删除模板')
  const choice = await ask(t.Name, '', options, undefined, true)
  if (!choice) return
  const Id = t.Id
  switch (choice) {
    case '重命名': {
      const Name = await ask('重命名模板', '', ['确定'], t.Name)
      if (Name === null) return
      await promptOp('rename', { Id, Name })
      break
    }
    case '创建副本':
      return add(Id === current.Id ? draft : (await promptOp('read', { Id })).Body, t.Name + ' 副本')
    case '设为默认':
      await promptOp('default', { Id })
      break
    case '显示模板文件':
      return call('Reveal', 'template', Id, '')
    case '查看历史文件':
      return call('Reveal', 'history', Id, '')
    case '从磁盘重新载入':
      if (await leave()) await select(kind, Id)
      return
    case '删除模板':
      if (Id === current.Id && !(await leave())) return
      if (!(await ask('删除「' + t.Name + '」？', '已保存内容将归档到历史版本。', ['删除']))) return
      await promptOp('delete', { Id })
      if (current.Id === Id) return select(kind, state.Defaults[kind])
      break
  }
  current = find(current.Id)
  header()
  renderList()
}

async function scan() {
  const result = await call('Skills', { Op: 'scan' })
  catalog = result.items || []
  const preferred = catalog.find((s) => s.name === selections.skills) || catalog[0]
  await select('skills', preferred?.name)
}
const urlError = '请填写公开仓库或目录地址，例如 https://github.com/owner/repo/tree/main/skills/demo'
function validGitHubURL(address) {
  if (!address) return true
  try {
    const url = new URL(address)
    if (url.origin !== 'https://github.com' || url.username || url.password || url.search) return false
    const [, owner, repo, view, branch, ...path] = url.pathname.replace(/\/$/, '').split('/')
    if (!owner || !repo) return false
    if (view === undefined) return true
    return !!branch && (view === 'tree' || (view === 'blob' && path.at(-1) === 'SKILL.md'))
  } catch {
    return false
  }
}
function renderUpdate() {
  const changed = githubURL() !== detail.githubURL
  const inactive = changed || !detail.githubURL || detail.issues.length > 0
  $('checkUpdate').hidden = inactive
  $('checkUpdate').disabled = !!(update.checking || update.installing)
  $('updateSkill').hidden = inactive || !update.available
  $('updateSkill').disabled = dirty || !!update.installing
  const invalid = $('githubURL').getAttribute('aria-invalid') === 'true'
  let message = ''
  if (invalid) message = urlError
  else if (changed) message = githubURL() ? '保存后自动检查更新' : '保存后停止检查更新'
  else if (update.checking) message = '正在检查 GitHub 最新版本…'
  else if (update.installing) message = '正在下载并校验更新…'
  else if (update.error) message = update.error
  else if (update.available) {
    const status = detail.installed ? '发现新版本' : '本地内容与 GitHub 有差异'
    message = dirty ? '请先保存或放弃修改，再更新' : status + '，更新时会备份并替换整个 Skill 目录'
  } else if (update.revision) {
    message = update.local === update.revision ? '已是最新版本' : '已是最新版本 · 本地有修改'
  }
  $('updateStatus').classList.toggle('warning', invalid || (!changed && !!update.error))
  if ($('updateStatus').textContent !== message) $('updateStatus').textContent = message
}
async function checkUpdate() {
  const selected = detail
  update = { checking: true }
  renderUpdate()
  try {
    const result = await call('Skills', { Op: 'check', Name: selected.name, Token: selected.token })
    if (detail === selected) update = result.update
  } catch (error) {
    if (detail === selected) update = { error: error.message || String(error) }
  }
  if (detail === selected) renderUpdate()
}
$('githubURL').oninput = () => {
  $('githubURL').setAttribute('aria-invalid', 'false')
  updateButtons()
}
$('checkUpdate').onclick = checkUpdate
click('updateSkill', async () => {
  if (dirty || !update.available) return
  update.installing = true
  renderUpdate()
  $('distribution').inert = true
  $('editor').readOnly = true
  try {
    const result = await call('Skills', {
      Op: 'update',
      Name: detail.name,
      Token: detail.token,
      Revision: update.revision,
      Local: update.local,
    })
    await skillResult(result)
    notify('已更新到最新版 · 原目录已备份')
  } finally {
    $('distribution').inert = false
    $('editor').readOnly = false
    update.installing = false
    renderUpdate()
    $('checkUpdate').focus()
  }
})
function renderSkills() {
  $('checks').replaceChildren()
  for (const agent of agents) {
    const label = el('label')
    const input = el('input')
    input.type = 'checkbox'
    input.checked = enabled.has(agent)
    input.onchange = () => {
      if (input.checked) enabled.add(agent)
      else enabled.delete(agent)
      updateButtons()
    }
    label.append(input, agent)
    $('checks').append(label)
  }
  const versions = detail.versions
  $('origins').hidden = versions.length < 2
  $('version').replaceChildren()
  for (const v of versions) {
    const title = v.origin + (v.link ? ' · 链接' : ' · 目录') + (v.group ? '　版本 ' + v.group : '　无效')
    const option = new Option(title, v.origin, false, v === origin)
    option.disabled = !v.group
    $('version').append(option)
  }
  const different = versions.some((v) => v.group > 1)
  $('compare').disabled = !different
  let info = detail.managed ? '已托管 · 共享库中的修改会应用到勾选的 Agent' : origin?.path || ''
  if (versions.length > 1)
    info = different ? '发现不同版本，请选择保留的目录。' : '目录内容一致，接管后合并为一份。'
  if (detail.sources.includes('公共目录'))
    info += ' 公共目录可能被多个 Agent 自动读取，接管时将备份并移出。'
  if (detail.issues.length) info = detail.issues.join(' · ') + '。' + info
  $('info').classList.toggle('warning', different || !!detail.issues.length)
  $('info').textContent = info
  $('info').title = origin?.path || ''
  updateButtons()
}
async function skillResult(result, edit = false) {
  if (!result.detail) return
  catalog = result.items || []
  $('filter').value = ''
  await select('skills', result.detail.name, edit, result.detail)
  $('list').querySelector('[aria-current=true]')?.scrollIntoView({ block: 'nearest' })
}
async function applySkill() {
  if (!origin?.group || $('activate').disabled) return false
  if (!validGitHubURL(githubURL())) {
    $('githubURL').setAttribute('aria-invalid', 'true')
    renderUpdate()
    $('githubURL').focus()
    return false
  }
  const list = [...enabled]
  if (!detail.managed || detail.issues.length) {
    const action = detail.managed ? '修复并应用' : '接管并应用'
    const message = [
      '保留 ' + origin.origin + ' 的完整目录（版本 ' + origin.group + '）。',
      origin.path,
      '直接启用给 ' + (list.join('、') || '无，仅保存在共享库') + '。',
      '原有同名目录和链接将备份，未勾选的入口会撤下。',
      detail.sources.includes('公共目录')
        ? '将移出 ~/.agents/skills 中的同名入口，依赖公共目录的其他工具也会受影响。'
        : '',
    ].join('\n')
    if (!(await ask(action + '「' + detail.name + '」？', message, [action]))) return false
  }
  const result = await call('Skills', {
    Op: 'apply',
    Name: detail.name,
    Source: origin.origin,
    Token: detail.token,
    Enabled: list,
    Body: draft,
    GitHubURL: githubURL(),
  })
  await skillResult(result)
  notify('已应用 · 新会话或重新加载后生效')
  return true
}
async function skillActions() {
  const options = ['打开文件夹', '重新扫描', '查看备份']
  if (detail.managed) options.push(detail.hasOriginals ? '恢复并解除' : '删除 Skill')
  const choice = await ask(
    detail.name,
    detail.versions.map((v) => v.path + (v.link ? ' → ' + v.link : '')).join('\n'),
    options,
    undefined,
    true,
  )
  if (!choice) return
  if (choice === '打开文件夹') return call('Reveal', 'skill', detail.name, origin?.origin || '共享库')
  if (choice === '查看备份') return call('Reveal', 'backups', '', '')
  if (!(await leave())) return
  if (choice === '重新扫描') return scan()
  const restore = choice === '恢复并解除'
  if (
    !(await ask(
      choice + '「' + detail.name + '」？',
      '将撤下已托管的入口，并归档当前共享目录。' + (restore ? '接管前的原件和链接将放回原处。' : ''),
      [choice],
    ))
  )
    return
  await call('Skills', { Op: restore ? 'restore' : 'delete', Name: detail.name, Token: detail.token })
  await scan()
  notify(restore ? '已恢复接管前的入口' : 'Skill 已归档')
}
$('version').onchange = async () => {
  const source = $('version').value
  if (draft !== original && !(await ask('放弃正文修改？', '切换来源会重新载入正文。', ['放弃修改']))) {
    $('version').value = origin.origin
    return
  }
  origin = detail.versions.find((v) => v.origin === source)
  draft = original = origin.body
  missing = editing = false
  renderSkills()
  renderEditor()
}
click('compare', () =>
  ask(
    '目录差异',
    detail.versions
      .map(
        (v) =>
          '版本 ' + v.group + ' · ' + v.origin + '\n' + v.path + '\n' + (v.difference || '与基准版本一致'),
      )
      .join('\n\n'),
    ['关闭'],
  ),
)
click('all', () => {
  enabled = new Set(agents)
  renderSkills()
})
click('none', () => {
  enabled.clear()
  renderSkills()
})
click('rescan', async () => {
  if (!(await leave())) return
  await scan()
  notify(
    '找到 ' + catalog.length + ' 个 Skill，' + catalog.filter((s) => s.issues.length).length + ' 个需检查',
  )
})
$('filter').oninput = renderList
async function manage(tab, report = false) {
  agentKind = tab
  const result = await promptOp('agents', { Kind: tab })
  const list = result.Agents
  const selected = list.find((a) => a.Name === agent)
  $('rules').setAttribute('aria-pressed', String(tab === 'append'))
  $('override').setAttribute('aria-pressed', String(tab === 'system'))
  $('agentList').replaceChildren()
  for (const a of list) {
    const indicator = a.Issue ? '  ⚠' : a.Connected ? '  ✓' : a.Detected ? '' : '  · 未发现'
    $('agentList').append(
      button(
        a.Name + indicator,
        () => {
          agent = a.Name
          return manage(tab)
        },
        a === selected ? 'chosen' : '',
      ),
    )
  }
  const panel = $('agentDetail')
  const a = selected
  panel.replaceChildren(el('h2', agent + (a.Connected ? ' · 已接入' : ' · 未接入')))
  $('report').textContent = report
    ? connected(tab).length + ' 个接入，' + list.filter((a) => a.Issue).length + ' 个异常'
    : ''
  if (!$('agents').open) $('agents').showModal()
  if (!a.Path) {
    panel.append('此 Agent 仅支持追加提示词。')
    return
  }
  const config = tab === 'system' && agent === 'Codex'
  const active = find(state.Active[tab])
  const help = a.Command
    ? '使用专用启动命令传入系统提示词。'
    : config
      ? '管理 config.toml 顶层的 model_instructions_file。'
      : state.Links
        ? '通过符号链接引用共享模板。'
        : '保存和切换时同步文件内容。'
  panel.append('~/' + a.Path, help, '当前选择　' + (active?.Name || '停用'))
  if (a.Issue) panel.append(el('div', a.Issue, 'warning'))
  const actions = el('div', '', 'row')
  if (a.Command && a.Connected)
    actions.append(
      button('复制启动命令', async () => {
        await call('CopyCommand', agent)
        $('report').textContent = '已复制启动命令'
      }),
    )
  if (!config && !a.Command && (a.Exists || a.Connected))
    actions.append(
      button('导入原件…', async () => {
        const text = (await promptOp('original', { Agent: agent, Kind: tab })).Body
        $('agents').close()
        await add(text, agent + ' 原始规则', tab)
      }),
    )
  actions.append(
    button(
      a.Connected ? '恢复并解除' : '接入…',
      async () => {
        const warning = tab === 'system' && active && !a.Connected ? risk + '\n' : ''
        const message = a.Connected
          ? '将还原接入前的文件或配置。'
          : '接入时会备份原件。' +
            (active
              ? '将启用「' + active.Name + '」。'
              : a.Command
                ? '将创建启动命令。'
                : '当前处于停用状态，会立即撤下该提示词入口。')
        if (
          !(await ask(
            (a.Connected ? '解除 ' : '接入 ') + agent + '？',
            warning + '~/' + a.Path + '\n\n' + message,
            [a.Connected ? '恢复并解除' : warning ? '接入并覆盖' : '确认接入'],
          ))
        )
          return
        await promptOp(a.Connected ? 'disconnect' : 'connect', { Kind: tab, Agent: agent, Approved: true })
        header()
        renderList()
        await manage(tab)
      },
      a.Connected ? '' : 'primary',
    ),
  )
  panel.append(actions)
}
click('rules', () => manage('append'))
click('override', () => manage('system'))
click('inspect', () => manage(agentKind, true))
click('folder', () => call('Reveal', 'data', '', ''))
click('done', () => $('agents').close())
click('manage', () => manage(isSkill() ? 'append' : kind))
click('scope', () => (state.Active[kind] && connected(kind).length ? activate(kind, '') : manage(kind)))
click('activate', () =>
  isSkill() ? applySkill() : activate(kind, state.Active[kind] === current.Id ? '' : current.Id),
)
click('stop', stop)
click('new', () => add())
click('edit', () => {
  editing = !editing
  renderEditor()
})
click('save', save)
click('more', () => (isSkill() ? skillActions() : templateActions(current)))
click('import', async () => {
  if (isSkill()) {
    if (await leave()) await skillResult(await call('Skills', { Op: 'import' }))
    return
  }
  const file = await call('ImportText')
  if (file) await add(file[1], file[0].replace(/\.[^.]+$/, ''))
})
for (const tab of tabs) click(tab, () => switchTo(tab))
async function command(name) {
  if (name?.startsWith('activate:')) {
    const [, tab, id] = name.split(':')
    return activate(tab, id)
  }
  if (name === 'skills') return switchTo(name)
  if (name === 'agents') return manage(isSkill() ? 'append' : kind)
  if ((name === 'quit' || name === 'close') && (await leave())) await call('Close', name === 'quit')
}
window.addEventListener('keydown', (event) => {
  if (!(event.metaKey || event.ctrlKey) || document.querySelector('dialog[open]')) return
  const keys = {
    s: save,
    n: () => add(),
    ',': () => command('agents'),
    q: () => command('quit'),
    w: () => command('close'),
    h: state?.Platform === 'windows' ? () => command('close') : undefined,
  }
  const action = keys[event.key.toLowerCase()]
  if (action) {
    event.preventDefault()
    run(action)
  }
})
window.addEventListener('focus', () => {
  if (!state || dirty || document.querySelector('dialog[open]')) return
  run(async () => {
    await promptOp('refresh', { Revision: '' })
    if (!isSkill()) {
      if (!find(current.Id)) return select(kind, state.Defaults[kind])
      const latest = await promptOp('read', { Id: current.Id })
      if (!dirty && (latest.Body !== original || missing)) await select(kind, current.Id, editing)
    }
  })
})
window.addEventListener('load', () =>
  run(async () => {
    await promptOp('list')
    await select('append')
    window.wails.Events.On('command', (e) => run(() => command(e.data)))
    window.wails.Events.On('tray', (e) =>
      run(() => (e.data.Op === 'stop' ? stop() : activate(e.data.Kind, e.data.Id))),
    )
    await command(await call('Ready'))
  }),
)
