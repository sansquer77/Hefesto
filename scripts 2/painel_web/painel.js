"use strict";
const $ = id => document.getElementById(id);
const dialog = document.querySelector('dialog[aria-labelledby="title"]');
const editor = $("editor");
const states = ["Pendente","Conferida","Legada","Revogada","Vencida"];
let pageNumber = 1, serial = 0, pending, report, lockedUser = "", dirty = false, busy = false;
let warningTimer, expiryTimer;

function element(tag, text="") {
  const node = document.createElement(tag);
  node.textContent = text;
  return node;
}
function button(text, run) {
  const b = element("button", text);
  b.type = "button";
  b.onclick = () => { if (!busy) Promise.resolve().then(run).catch(notify); };
  return b;
}
function notify(error) {
  const target = $(dialog.open ? "error" : "notice");
  target.textContent = error.message;
  target.scrollIntoView({block:"nearest"});
}
function sessionLock() {
  $("catalog").close();
  $("audit").open = false;
  stopAudit();
  clearTimeout(warningTimer); clearTimeout(expiryTimer);
  $("warning").hidePopover();
  if (dialog.open) {
    lockedUser = $("identity").textContent;
    dialog.close();
    $("login").elements.user.value = lockedUser;
    $("login").elements.user.readOnly = true;
    $("notice").textContent = "Entre com a mesma conta para retomar o formulário. Recarregar descarta a edição.";
  }
  clearTimeout(pending); serial++; report = null;
  $("home").hidden = $("logout").hidden = true;
  $("identity").textContent = "";
  $("login").hidden = false;
}
function save(blob, name) {
  const link = element("a");
  link.href = URL.createObjectURL(blob);
  link.download = name.replace(/[/\\]/g,"-");
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 30000);
}
async function api(op, data = {}) {
  const json = JSON.stringify(data);
  if (new Blob([json]).size > 32*1024*1024) throw Error("O envio ultrapassa 32 MiB com a codificação. Confira o tamanho dos arquivos.");
  let response;
  try {
    response = await fetch("/" + op, {
      method: "POST", headers: {"Content-Type":"application/json"}, body: json
    });
  } catch {
    throw Error("Conexão interrompida. Confira o histórico antes de reenviar uma decisão.");
  }
  if (response.status === 401) {
    if (op === "login") throw Error("Confira usuário e senha. Após seis tentativas, aguarde um minuto.");
    sessionLock();
    if (op === "listar") return;
    throw Error("Sessão expirada. Entre novamente para continuar.");
  }
  if (!response.ok) {
    const error = await response.json().catch(() => ({}));
    throw Error(error.message || (response.status === 413 ? "Envio acima do limite permitido." : "Não foi possível concluir. Confira o acesso e tente atualizar a página."));
  }
  if (response.headers.has("Content-Disposition")) {
    const suffix = data.id ? "-" + data.id + "-v" + data.version : "";
    const date = new Date().toISOString().slice(0,19).replaceAll(":","-");
    save(await response.blob(), "Hefesto-" + op + suffix + "-" + date + "Z" + (op==="calculadora"?".json":op==="achados"?"."+data.formato:op==="pt"?".docx":".pdf"));
    return;
  }
  return response.json();
}
function draw(data) {
  const table = document.querySelector("#home > .scroll tbody");
  table.replaceChildren();
  pageNumber = data.page;
  $("position").textContent = "Página " + data.page + " de " + data.pages;
  $("prev").disabled = data.page <= 1;
  $("next").disabled = data.page >= data.pages;
  $("count").textContent = data.matched + " de " + data.total + " versões";
  $("empty").hidden = data.matched > 0;
  $("empty").textContent = data.total ? "Nenhuma versão corresponde aos filtros." : "Registre a primeira campanha para começar.";
  $("pdf").disabled = !data.matched;
  for (const card of $("cards").children) card.setAttribute("aria-pressed", String(card.dataset.state === $("state").value));
  for (const row of data.rows) {
    const tr = element("tr");
    for (const key of ["id","version","company","creator","owner","end","state"]) {
      const td = element("td", key === "state" ? "" : row[key]);
      if (key === "state") {
        const badge = element("span", row.state);
        badge.className = "badge";
        badge.dataset.state = row.state;
        td.append(badge);
      }
      if (key === "end") td.textContent = row.end.slice(0,16).replace("T"," ");
      tr.append(td);
    }
    const cell = element("td");
    const open = button("Gerenciar", () => manage(row));
    open.setAttribute("aria-description", row.id + " · versão " + row.version);
    cell.append(open); tr.append(cell); table.append(tr);
  }
}
function schedule() {
  clearTimeout(pending);
  serial++;
  $("pdf").disabled = true;
  pending = setTimeout(()=>refresh(1).catch(notify),250);
}
async function refresh(page=pageNumber) {
  clearTimeout(pending);
  const id = ++serial;
  $("pdf").disabled = true;
  const options = {page, size:Number($("size").value), query:$("filter").value,
    owner:$("owner").value, state:$("state").value, start:$("from").value, end:$("until").value};
  if (options.start && options.end && options.start > options.end && !$("home").hidden) {
    draw({page:1,pages:1,matched:0,total:0,rows:[]});
    $("empty").textContent = "Escolha uma data final igual ou posterior à inicial.";
    return;
  }
  if ($("home").hidden && options.start > options.end && options.end) $("until").value = options.end = "";
  const data = await api("listar",options);
  if (!data || id !== serial) return;
  report = {options, snapshot:data.snapshot, count:data.matched};
  if (lockedUser && data.user !== lockedUser) return location.reload();
  $("notice").textContent = "";
  $("identity").textContent = data.user;
  $("home").hidden = $("logout").hidden = false;
  $("login").hidden = true;
  clearTimeout(warningTimer); clearTimeout(expiryTimer);
  warningTimer = setTimeout(() => $("warning").showPopover(), Math.max(0,data.remaining-120)*1000);
  expiryTimer = setTimeout(sessionLock, data.remaining*1000);
  if (lockedUser) {
    lockedUser = "";
    $("login").elements.user.readOnly = false;
    dialog.showModal();
  }

  const owner = $("owner").value;
  $("owner").replaceChildren(new Option("Todos",""));
  for (const value of data.owners) $("owner").add(new Option(value,value));
  $("owner").value = owner;
  if ($("owner").selectedIndex < 0) $("owner").selectedIndex = 0;
  const total = Object.values(data.counts).reduce((a,b)=>a+b,0);
  $("cards").replaceChildren();
  for (const state of ["",...states]) {
    const card = button(state || "Campanhas", () => {
      $("filters").reset();
      $("state").value = state;
      schedule();
    });
    card.dataset.state = state;
    card.append(element("b", state ? (data.counts[state] || 0) : total));
    $("cards").append(card);
  }
  draw(data);
}

function field(key, title, type="text", required=true, parent=editor, value="") {
  const label = element("label", title);
  const input = element(type==="area" ? "textarea" : "input");
  if (type !== "area") input.type = type;
  input.name = key; input.required = required;
  if (type !== "file") input.value = value;
  if (type === "number") input.min = key==="versao" ? 1 : 0;
  if (type === "datetime-local") input.step = 1;
  if (key === "reports") {input.multiple = true; input.accept = ".md";}
  if (key === "roe" && type === "file") input.accept = ".md,.docx,.txt";
  label.append(input); parent.append(label);
  return input;
}
function attachment(file, limit=16777216) {
  if (!file?.size || file.size > limit) throw Error("Arquivo vazio ou acima do limite de " + limit + " bytes.");
  return new Promise((resolve,reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve({name:file.name,data:reader.result.split(",")[1]});
    reader.onerror = () => reject(Error("Não foi possível ler o arquivo."));
    reader.readAsDataURL(file);
  });
}
function clearForm() {
  editor.replaceChildren(); editor.onsubmit = null;
  $("error").textContent = ""; dirty = false;
}
function canDiscard() {
  return !busy && (!dirty || confirm("Descartar as alterações deste formulário?"));
}
function finish(message) {
  clearForm();
  dialog.close();
  $("details").replaceChildren(); $("actions").replaceChildren();
  $("success").textContent = message;
  $("notice").textContent = "";
}
async function task(fn) {
  if (busy) return;
  busy = true;
  $("error").textContent = "";
  editor.setAttribute("aria-busy","true");
  editor.inert = true;
  try { await fn(); } catch (e) { notify(e); }
  finally { editor.inert = false; busy = false; editor.removeAttribute("aria-busy"); }
}

function registration(seed={}) {
  clearForm();
  $("title").textContent = "Registrar campanha ou versão";
  $("actions").replaceChildren(); $("details").replaceChildren();
  const steps = ["Identificação","Escopo e suportes","Conferência e ROE"];
  const nav = element("ol"); nav.className="steps";
  const sections = steps.map(title => {
    nav.append(element("li",title));
    return element("fieldset");
  });
  const [main, scope, final] = sections;
  const foot = element("div"); foot.className="bar";
  const back = button("Voltar",()=>show(index-1));
  const next = element("button");
  foot.append(back,next);
  editor.append(nav,...sections,foot);
  let index = 0, manifest;
  function show(i) {
    index = i;
    sections.forEach((s,k)=>{
      s.hidden = s.disabled = k!==i;
      nav.children[k].setAttribute("aria-current", k===i ? "step" : "false");
    });
    next.textContent = i===2 ? "Registrar" : "Continuar";
    back.hidden = !i;
    $("error").textContent = "";
    dialog.scrollTop = 0;
  }
  const importFile = field("manifesto","Importar manifesto JSON (opcional)","file",false,main);
  importFile.accept = ".json";
  importFile.onchange = () => task(async ()=>{
    if (!importFile.files.length) return;
    if (!confirm("Substituir os dados do formulário pelo manifesto selecionado?")) {
      importFile.value = ""; return;
    }
    const result = await api("manifesto",{manifesto:await attachment(importFile.files[0],65536)});
    registration(result.manifesto);
    dirty = true;
  });
  const grid = element("div"); grid.className="grid";
  main.append(grid);
  const inputs = {};
  for (const [k,label,type] of [["campanha","Código da campanha"],["versao","Versão","number"],
       ["empresa","Empresa"],["responsavel","Responsável na ROE"],["roe","Referência da ROE"],
       ["inicio","Início UTC","datetime-local"],["fim","Fim UTC","datetime-local"]]) {
    let value = seed[k] ?? (k==="versao" ? 1 : "");
    if (type==="datetime-local") value=value.slice(0,-1);
    inputs[k]=field(k,label,type,true,grid,value);
  }
  const hint = element("p","Use a versão 1 para um novo trabalho. Informe datas e horas em UTC.");
  const origin = element("p");
  async function showCreator(suggest) {
    const id = inputs.campanha.value.trim();
    const currentVersion = inputs.versao.value;
    const data = id ? await api("origem",{id}) : {creator:$("identity").textContent,version:1};
    if (id !== inputs.campanha.value.trim() || !origin.isConnected) return;
    origin.textContent = "Iniciada por " + data.creator + " · Autoria permanente da campanha";
    if (suggest && inputs.versao.value === currentVersion) inputs.versao.value = data.version;
    hint.textContent = "Próxima versão sugerida: " + data.version + ". Datas e horas em UTC.";
  }
  main.append(origin, hint);
  inputs.campanha.oninput = () => {origin.textContent = "";};
  inputs.campanha.onchange = () => showCreator(true).catch(notify);
  queueMicrotask(()=>showCreator(false).catch(notify));
  scope.append(element("p","Um nome ou IP por linha. Infraestrutura aceita somente IPs individuais."));
  const addresses = element("div"); addresses.className="grid";
  scope.append(addresses);
  for (const [k,title] of [["ativos","Ativos"],["exclusoes","Exclusões (opcional)"],["infraestrutura","Infraestrutura (opcional)"]])
    inputs[k]=field(k,title,"area",k==="ativos",addresses,(seed[k]||[]).join("\n"));
  const ai = field("usarIA","Registrar provedor de IA","checkbox",false,scope);
  ai.checked = !!seed.ia;
  const aiGrid = element("fieldset"); aiGrid.className="grid"; scope.append(aiGrid);
  const aiFields = {};
  for (const [key,title] of Object.entries({provedor:"Provedor",modelo:"Modelo",provedor_final:"Provedor final",homologacao:"Homologação",classe_dados:"Classe de dados",retencao_dias:"Retenção em dias",limite_centavos_brl:"Limite em centavos de real"}))
    aiFields[key]=field(key,title,["retencao_dias","limite_centavos_brl"].includes(key)?"number":"text",true,aiGrid,seed.ia?.[key]??"");
  ai.onchange = () => {aiGrid.disabled = aiGrid.hidden = !ai.checked;};
  ai.onchange();
  scope.append(element("h3","Evidências opcionais"),element("p","Selecione o Markdown original para calcular o SHA-256 ou informe o hash. Para arquivos sem identificação, registre a conciliação independente."));
  const supports = element("div");
  function addSupport(item={}) {
    const box = element("div"); box.className="support";
    field("tarefa","Tarefa","text",true,box,item.tarefa);
    const file = field("source","Relatório para calcular o hash","file",false,box);
    file.accept=".md";
    const hash=field("sha256","SHA-256","text",true,box,item.sha256);
    hash.pattern="[a-f0-9]{64}";
    file.onchange = () => task(async ()=>{
      const f=file.files[0];
      if (!f) return;
      hash.value="";
      if (!f.size || f.size>4000000) throw Error("Selecione um Markdown de até 4 MB.");
      const bytes = await crypto.subtle.digest("SHA-256",await f.arrayBuffer());
      hash.value=Array.from(new Uint8Array(bytes),n=>n.toString(16).padStart(2,"0")).join("");
    });
    field("conciliacao","Conciliação (se necessária)","text",false,box,item.conciliacao);
    box.append(button("Remover suporte",()=>{box.remove(); dirty=true;}));
    supports.append(box);
  }
  for (const item of seed.evidencias||[]) addSupport(item);
  scope.append(supports,button("Adicionar suporte",()=>{addSupport();dirty=true;}));
  const utc = v => v + (v.length===16?":00Z":"Z");
  function collect() {
    const m={};
    for (const [k,input] of Object.entries(inputs)) {
      const v=input.value.trim();
      m[k]=input.type==="number"?Number(v):input.type==="datetime-local"?utc(v):
        input.type==="textarea"?v.split(/\n|,/).map(t=>t.trim()).filter(Boolean):v;
    }
    m.ia=ai.checked?Object.fromEntries(Object.entries(aiFields).map(([key,f])=>[key,f.type==="number"?Number(f.value):f.value.trim()])):null;
    if (supports.children.length || seed.evidencias) m.evidencias=[...supports.children].map(box=>{
      const entry={};
      for (const f of box.querySelectorAll("input[type=text]")) if (f.value.trim()) entry[f.name]=f.value.trim();
      return entry;
    });
    return m;
  }
  const fileFor = m => new File([JSON.stringify(m)],"manifesto.json",{type:"application/json"});
  editor.onsubmit = e=>{
    e.preventDefault();
    if (index===0) {
      if (inputs.inicio.valueAsNumber>=inputs.fim.valueAsNumber) return notify(Error("O fim deve ser posterior ao início."));
      return show(1);
    }
    task(async ()=>{
      if (index===1) {
        const m=collect();
        manifest=await attachment(fileFor(m),65536);
        await api("manifesto",{manifesto:manifest});
        const line="Manifesto Hefesto — "+JSON.stringify(m);
        final.replaceChildren(element("h3",m.campanha+" · v"+m.versao+" · "+m.empresa),
          element("p","Antes de assinar, inclua a linha abaixo em um único parágrafo da ROE. Se já estiver assinada, confira a correspondência sem editar o original."),
          element("pre",line),button("Copiar linha da ROE",async ()=>{
            await navigator.clipboard.writeText(line);
            $("copied").textContent="Linha copiada.";
          }),button("Baixar manifesto JSON",()=>save(fileFor(m),"manifesto-"+m.campanha+"-v"+m.versao+".json")));
        const feedback=element("span"); feedback.id="copied"; feedback.setAttribute("role","status"); final.append(feedback);
        field("documento","ROE da versão (.md ou .docx)","file",true,final).accept=".md,.docx,.txt";
        show(2);
      } else {
        await api("registrar",{manifesto:manifest,roe:await attachment(editor.elements.documento.files[0])});
        finish("Versão registrada. Aguarda conferência de outra pessoa.");
        $("filters").reset();
        await refresh();
      }
    });
  };
  show(0);
}
function compareReview(data) {
  const section = element("section", "");
  section.id = "review";
  section.append(element("h3", "Conferência documental"), element("p", "SHA-256 da ROE · " + data.sha256));
  const grid = element("div", "");
  grid.className = "comparison";
  for (const [title, source] of [["Versão anterior", data.anterior], ["Manifesto atual", data.manifesto], ["ROE enviada", data.roe]]) {
    if (!source) continue;
    const column = element("div", "");
    column.append(element("b", title), element("pre", JSON.stringify(source, null, 2)));
    grid.append(column);
  }
  section.append(grid);
  const label = element("label", "");
  const check = element("input", "");
  check.type = "checkbox"; check.name = "atestado"; check.required = true;
  label.append(check, " Conferi assinatura, escopo, janela e vínculos das evidências no registro independente. A autorização externa permanece não verificada pelo sistema.");
  section.append(label);
  return section;
}
function configure(op, row={}) {
  if (!canDiscard()) return;
  clearForm();
  $("details").hidden=true;
  if (["registrar","revisar","pt"].includes(op)) field("roe","ROE da versão (.md ou .docx)","file");
  if (["revogar","revisar"].includes(op)) field("referencia","Referência da decisão");
  if (op === "revisar") {
    field("soc","Protocolo do SOC");
    field("registro","Referência independente da autorização");
  }
  if (["relatorio","pt"].includes(op) && row.state==="Conferida") field("reports","Relatórios Hefesto do teste (.md, opcionais)","file",false);
  if (["achados","pt","relatorio"].includes(op))
    editor.append(element("p","Referências sem validação independente ficam pendentes de conferência, mesmo com a ROE conferida."));
  let calculatorForm;
  if (op === "calculadora") {
    editor.append(element("p","Anexe todos os relatórios desta versão, inclusive os que registram zero achados. Confira a lista antes do download."));
    field("reports","Relatórios Markdown","file").onchange=()=>{
      $("calculator")?.remove(); calculatorForm=null;
      submit.textContent="Preparar testes";
    };
  }
  if (op === "achados") {
    field("reports","Relatórios Markdown vinculados à versão","file");
    const label = element("label","Formato dos achados");
    const select = element("select");
    select.name="formato";
    for (const [key,name] of Object.entries({xlsx:"Excel",csv:"CSV",json:"JSON"})) select.add(new Option(name,key));
    label.append(select); editor.append(label);
  }
  if (op === "pt") {
    field("strategy","Estratégia de teste aprovada","area");
    for (const key of ["Ordem de serviço","Título do teste","Período analisado","Elaborado por","Universo","Fonte","Critério","Amostra"])
      field(key,key,"text",false);
  }
  const submit = element("button", {registrar:"Registrar",revisar:"Comparar ROE e manifesto",revogar:"Confirmar revogação",pt:"Conferir e gerar minuta",calculadora:"Preparar testes",achados:"Baixar achados",relatorio:"Baixar PDF"}[op]);
  if (["relatorio","pt"].includes(op) && row.state!=="Conferida")
    editor.prepend(element("p","Sem suportes nesta situação. Anexos exigem uma versão conferida e vigente."));
  editor.append(submit);
  editor.oninput=()=>{
    dirty=true;
    if ($("preview")) { $("preview").remove(); submit.textContent="Conferir e gerar minuta"; }
  };
  if (op === "revisar") editor.elements.roe.onchange = () => {
    $("review")?.remove();
    submit.textContent = "Comparar ROE e manifesto";
  };
  editor.onsubmit = async e => {
    e.preventDefault(); if (busy) return; busy=true; submit.disabled = true;
    $("error").textContent = "";
    try {
      const data = {id:row.id, version:row.version};
      for (const input of editor.elements) {
        if (!input.name) continue;
        if (input.type === "checkbox") data[input.name] = input.checked;
        else if (input.type !== "file") data[input.name] = input.value;
        else if (input.multiple) {
          const files = [...input.files];
          if (files.length>30 || files.reduce((n,f)=>n+f.size,0)>24*1024*1024) throw Error("Confira o limite de 30 relatórios e o tamanho total de envio.");
          data.reports=await Promise.all(files.map(f=>attachment(f,4000000)));
        }
        else data[input.name] = await attachment(input.files[0]);
      }
      if (op === "calculadora") {
        if (!calculatorForm) {
          const info=await api("prever-calculadora",data);
          if (submit.isConnected) calculatorForm=calculatorPreview(info,submit,row);
          return;
        }
        data.form=calculatorForm();
      }
      if (op === "revisar" && !$("review")) {
        const preview = await api("comparar", data);
        if (submit.isConnected) {
          submit.before(compareReview(preview));
          submit.textContent = "Registrar conferência humana";
          $("review").scrollIntoView({block:"start"});
        }
        return;
      }
      if (op === "revogar" && !confirm("Revogar esta versão definitivamente?")) return;
      if (op === "pt" && !$("preview")) {
        const info = await api("conferir",data);
        const preview = element("section"); preview.id="preview";
        preview.append(element("h3","Conclusão e evidências"),element("p",info.conclusion || "Pendência: conclusão ausente."),
          element("pre",info.evidence.map(r=>r.join(" · ")).join("\n\n") || "Sem evidências. A minuta indicará a limitação."));
        submit.before(preview);
        preview.scrollIntoView({block:"nearest"});
        submit.textContent="Confirmar e baixar Word";
        return;
      }
      await api(op,data);
      finish({calculadora:"JSON da calculadora exportado.",achados:"Achados exportados.",pt:"Minuta gerada.",relatorio:"PDF gerado.",revisar:"Conferência humana registrada.",revogar:"Versão revogada."}[op]); await refresh();
    } catch(error) {notify(error);} finally {busy=false; submit.disabled = false;}
  };
}

async function manage(row) {
  const data = await api("detalhes",row);
  row.state=data.state;
  const first=data.history[0][0], m=first.manifesto;
  $("title").textContent = row.id + " · v" + row.version + " · " + row.state;
  const actions=$("actions"), details=$("details");
  actions.replaceChildren(); clearForm();
  details.hidden=false;
  details.replaceChildren(element("h3",m.empresa+" · Responsável na ROE: "+m.responsavel),
    element("p","Iniciada por "+data.creator+" · Versão registrada por "+first.autor),
    element("p",m.roe+" · "+m.inicio+" — "+m.fim),
    element("p",m.ativos.length+" ativos · "+m.exclusoes.length+" exclusões · "+(m.evidencias?.length||0)+" suportes"));
  for (const [e] of data.history) {
    details.append(element("p",[e.utc, {registrar:"Cadastro",revisar:"Conferência",revogar:"Revogação"}[e.acao],e.autor,e.referencia,e.soc,e.registro].filter(Boolean).join(" · ")));
  }
  const raw=element("details");
  raw.append(element("summary","Manifesto e registros completos"),element("pre",JSON.stringify(data.history,null,2)));
  details.append(raw);
  const own=[first.autor,m.responsavel].some(u=>u.toLowerCase()===$("identity").textContent.toLowerCase());
  if (own && row.state==="Pendente") details.prepend(element("p","Solicite a conferência a outra pessoa. O preparador e o responsável não podem revisar esta versão."));
  actions.append(button("Resumo",()=>{if(canDiscard()){clearForm();details.hidden=false;}}));
  if (row.state!=="Superada") actions.append(button("Nova versão",()=>{
    if(canDiscard()) registration({...m,versao:m.versao+1,evidencias:undefined});
  }));
  for (const [op,title] of Object.entries({revisar:"Revisar",revogar:"Revogar",calculadora:"Exportar para calculadora",achados:"Exportar achados",relatorio:"Relatório PDF",pt:"Papel de trabalho"})) {
    if (["achados","calculadora"].includes(op) && row.state!=="Conferida") continue;
    if (op==="revisar" && (own || row.state!=="Pendente")) continue;
    if (op==="revogar" && ["Revogada","Superada"].includes(row.state)) continue;
    actions.append(button(title,()=>configure(op,row)));
  }
  actions.append(button("Catálogos oficiais",()=> $("openCatalog").onclick()));
  dialog.showModal();
}
$("new").onclick = () => {registration();dialog.showModal();};
$("login").onsubmit = async e => {
  e.preventDefault();
  try {await api("login",Object.fromEntries(new FormData(e.target))); await refresh();}
  catch(error) {notify(error);} finally {
    e.target.elements.password.value="";
  }
};
$("logout").onclick = () => api("sair").then(()=>location.reload()).catch(notify);
$("close").onclick = () => {if(canDiscard()) finish("");};
dialog.oncancel = e => { e.preventDefault(); $("close").click(); };
editor.addEventListener("input",()=>{dirty=true;});
window.addEventListener("beforeunload",e=>{if(dirty){e.preventDefault();e.returnValue=true;}});
for (const state of [...states,"Superada"]) $("state").add(new Option(state,state));
$("prev").onclick = ()=> refresh(pageNumber-1).catch(notify);
$("next").onclick = ()=> refresh(pageNumber+1).catch(notify);
$("size").onchange = schedule;
$("filters").oninput = schedule;
$("filters").onreset = () => queueMicrotask(schedule);
$("filters").onsubmit = e=>{e.preventDefault();schedule();};
$("refresh").onclick = () => refresh().catch(notify);
$("renew").onclick = sessionLock;
$("pdf").onclick = () => {
  if (report && confirm("Exportar as "+report.count+" versões filtradas de todas as páginas?"))
    api("painel",{...report.options,snapshot:report.snapshot}).catch(notify);
};

let auditTimer, auditRevision=0, auditPaused=false, auditReport;
function stopAudit() {
  clearTimeout(auditTimer);
  auditRevision++;
  auditReport=null;
  $("auditPdf").disabled=true;
  $("auditRows").replaceChildren();
  for (const id of ["auditStatus","auditStats","auditHash","auditQuery"]) $(id).textContent="";
  $("auditQuery").value="";
  auditPaused=false;
  $("auditPause").textContent="Pausar";
}
async function readAudit() {
  clearTimeout(auditTimer);
  if (!$("audit").open || document.hidden || $("home").hidden) return;
  const revision=++auditRevision, query=$("auditQuery").value;
  const status=$("auditStatus");
  $("auditPdf").disabled=true;
  status.textContent="Verificando a réplica…";
  try {
    const data=await api("auditor",{query});
    if (revision!==auditRevision) return;
    status.removeAttribute("data-alert");
    status.textContent=data.source+" · "+(data.total?"Cadeia verificada":"Sem eventos")+" · "+data.checked+
      (auditPaused?" · Atualização pausada":" · Atualização automática");
    $("auditStats").textContent="Exibindo "+data.rows.length+" mais recentes de "+data.matched+
      " filtrados · Total "+data.total+" · Solicitações "+(data.counts.requests||0)+
      " · Resultados "+(data.counts.results||0)+" · Erros "+(data.counts.errors||0);
    $("auditHash").textContent=(data.anchored?"Checkpoint localizado":"Sem checkpoint externo")+" · SHA-256 final "+data.head;
    $("auditRows").replaceChildren();
    for (const row of data.rows) {
      const tr=element("tr");
      if (row.is_error) tr.dataset.error="true";
      for (const k of ["id","recorded_at","agent_key","task_id","tool","tool_use_id","phase","status"])
        tr.append(element("td",(row[k]??"—")+(k==="status" && row.is_error?" · ERRO":"")));
      $("auditRows").append(tr);
    }
    auditReport={query,head:data.head};
    $("auditPdf").disabled=!data.matched || data.matched>1000;
    if (data.matched>1000) $("auditStats").textContent+=" · Refine a busca para exportar.";
    if (!auditPaused) auditTimer=setTimeout(readAudit,10000);
  } catch(error) {
    if (revision!==auditRevision) return;
    auditPaused=true;
    $("auditPause").textContent="Retomar";
    status.dataset.alert="true";
    status.textContent=error.message+" Monitor pausado.";
    $("auditRows").replaceChildren();
    $("auditStats").textContent=$("auditHash").textContent="";
  }
}
$("audit").ontoggle=()=>$("audit").open?readAudit():stopAudit();
$("auditRefresh").onclick=readAudit;
$("auditPause").onclick=()=>{
  auditPaused=!auditPaused;
  $("auditPause").textContent=auditPaused?"Retomar":"Pausar";
  if (auditPaused) {
    clearTimeout(auditTimer);
    $("auditStatus").textContent=$("auditStatus").textContent.replace("Atualização automática","Atualização pausada");
  } else readAudit();
};
$("auditQuery").oninput=()=>{
  auditRevision++;
  clearTimeout(auditTimer);
  $("auditPdf").disabled=true;
  auditTimer=setTimeout(readAudit,350);
};
$("auditPdf").onclick=()=>api("auditor-pdf",auditReport).catch(e=>{$("auditStatus").textContent=e.message;});
document.addEventListener("visibilitychange",()=>{
  if (!document.hidden && !auditPaused) readAudit();
});

refresh().catch(notify);

const catalog = $("catalog");
let sourceKind = "CVE", catalogPage = 1, catalogRevision = 0;
const searches = {CVE:"", CWE:""};
async function consult(page=1) {
  const kind = sourceKind, query = $("catalogQuery").value.trim();
  searches[kind] = query;
  const rev = ++catalogRevision;
  const info=$("catalogInfo"), list=$("catalogRows");
  list.replaceChildren();
  $("catalogPage").textContent="";
  $("catalogBack").disabled=$("catalogNext").disabled=true;
  info.textContent="Consultando a cópia local…";
  try {
    const data = await api("catalogo",{kind,query,page});
    if (rev!==catalogRevision || !catalog.open) return;
    catalogPage=page;
    const source=kind==="CVE" ? "CVE List V5 · "+data.cve_commit : "MITRE CWE · "+data.cwe_versao;
    info.textContent=source+" · Importado em "+data.importado_utc+" · "+(data.rows.length?"Abra um registro para consultar os detalhes.":"Nenhum resultado nesta versão.");
    for (const [code,state,description] of data.rows) {
      const card=element("details"), detail=element("pre","Carregando…");
      card.append(element("summary",code+" · "+state+" — "+description),detail);
      card.ontoggle=async()=>{
        if (!card.open || detail.dataset.loaded) return;
        try {
          const record=await api("catalogo",{kind,detail:code});
          if (record.catalogo_sha256!==data.catalogo_sha256) throw Error("A base mudou. Consulte novamente.");
          for (const [title,value] of record.sections)
            detail.before(element("p",title+" · "+value));
          detail.before(element("h3","Registro de origem"));
          detail.textContent=record.original;
          detail.dataset.loaded="1";
        } catch(e) {detail.textContent=e.message;}
      };
      list.append(card);
    }
    $("catalogPage").textContent="Página "+page;
    $("catalogBack").disabled=page===1;
    $("catalogNext").disabled=!data.more;
  } catch(e) {if (rev===catalogRevision) info.textContent=e.message;}
}
function switchCatalog(kind) {
  sourceKind=kind;
  for (const tab of $("sources").children) {
    const active=tab.id==="tab"+kind;
    tab.setAttribute("aria-selected",String(active));
    tab.tabIndex=active?0:-1;
  }
  $("catalogPanel").setAttribute("aria-labelledby","tab"+kind);
  $("catalogQuery").placeholder=kind==="CVE"?"CVE-AAAA-NNNN ou descrição original":"CWE-NNN ou descrição original";
  $("catalogQuery").value=searches[kind];
  consult();
}
$("openCatalog").onclick=()=>{catalog.showModal();switchCatalog(sourceKind);$("catalogQuery").focus();};
$("catalogClose").onclick=()=>catalog.close();
catalog.onclose=()=>{
  catalogRevision++;
  $("catalogRows").replaceChildren();
  $("catalogQuery").value=searches.CVE=searches.CWE="";
};
for (const kind of ["CVE","CWE"]) $("tab"+kind).onclick=()=>switchCatalog(kind);
$("sources").onkeydown=e=>{
  if (["ArrowLeft","ArrowRight"].includes(e.key)) {
    e.preventDefault();
    switchCatalog(sourceKind==="CVE"?"CWE":"CVE");
    $("tab"+sourceKind).focus();
  }
};
$("catalogForm").onsubmit=e=>{e.preventDefault();consult();};
$("catalogBack").onclick=()=>consult(catalogPage-1);
$("catalogNext").onclick=()=>consult(catalogPage+1);
$("catalogQuery").oninput=()=>{$("catalogBack").disabled=$("catalogNext").disabled=true;};
function calculatorPreview(info, submit, row) {
  const area = element("section");
  area.id="calculator";
  submit.before(area);
  function control(parent,label,value="",options=null,required=false) {
    const wrap=element("label",label);
    const input=element(options?"select":"input");
    if(options) for(const option of options) input.add(new Option(option||"—",option));
    input.value=value;
    input.required=required;
    wrap.append(input); parent.append(wrap);
    return input;
  }
  function grid(parent) {
    const box=element("div"); box.className="grid"; parent.append(box); return box;
  }
  const read=inputs=>Object.fromEntries(Object.entries(inputs).map(([k,v])=>[k,v.value]));
  area.append(element("h3","Trabalho · Régua V7.0"),element("p",info.meta.empresa+" · "+info.meta.autor+" · v"+info.meta.rev));
  const meta={}, fields=grid(area);
  for(const [key,title] of Object.entries({titulo:"Título",os:"Ordem de serviço",data:"Data",obj:"Objetivo",just:"Justificativa geral (opcional)"}))
    meta[key]=control(fields,title,info.meta[key]||"",null,key!=="just");
  meta.data.type="date";
  const apps=[], entries=[], siglas=new Set(), appList=element("div"), list=element("div");
  const total=element("h3");
  function application() {
    const group=grid(appList);
    const app={sigla:control(group,"Sigla","",null,true),nome:control(group,"Aplicação","",null,true),
      tier:control(group,"Tier","",["",...info.tiers],true),bia:control(group,"BIA","",["","Sim","Não"],true)};
    apps.push(app);
    if(apps.length>1) group.append(button("Remover aplicação",()=>{apps.splice(apps.indexOf(app),1);group.remove();}));
  }
  area.append(element("h3","Aplicações"),appList,button("Adicionar aplicação",application),total,
    element("p","Confira também os testes sem falha. Zero achados não confirma a efetividade. O CWE só é preenchido após validação independente."),
    list);
  application();
  const labels={efetivo:"Controle efetivo?",expo:"Exposição",priv:"Privilégio",det:"Detecção",tech:"Técnica",exploitMaturity:"Maturidade",cont:"Contenção",recorrente:"Recorrente",recorrenciaConfirmada:"Recorrência confirmada",mitig:"Mitigação",atq:"ATQ",atqRel:"ATQ relacionado"};
  let serial=0;
  function updateCount(){total.textContent=entries.length+" teste(s) para exportar";}
  function add(source) {
    const card=element("fieldset");
    card.append(element("legend",source?source.task+" · "+source.status+" · "+(source.cwe||"Sem CWE conferido"):"Teste adicional"));
    const main=grid(card);
    const fields={
      item:control(main,"Item",row.id+"-"+String(++serial).padStart(2,"0"),null,true),
      sigla:control(main,"Sigla da aplicação",apps[0].sigla.value,null,true),
      desc:control(main,"Descrição do teste",source?.desc||"",null,true),
      efetivo:control(main,labels.efetivo,"",["",...info.options.efetivo],true)
    };
    siglas.add(fields.sigla);
    const advanced=element("details"); advanced.append(element("summary","Parâmetros da régua e mitigação"));
    const params=grid(advanced);
    for(const [key,values] of Object.entries(info.options)) {
      if(key!=="efetivo") fields[key]=control(params,labels[key],values.includes("")?"":"Não",values);
    }
    fields.recorrenciaRef=control(params,"Referência de recorrência");
    fields.mitigDesc=control(params,"Descrição da mitigação");
    const flags={};
    for(const [key,keys] of Object.entries(info.flags)) {
      flags[key]={};
      for(const k of keys) flags[key][k]=control(params,(key==="imp"?"Impacto ":"Viabilidade ")+k,"Não",["Não","Sim"]);
    }
    card.append(advanced);
    const get=()=>({...read(fields),origin:source?.origin||"manual",cwe:source?.cwe||"",imp:read(flags.imp),viab:read(flags.viab)});
    entries.push(get);
    if(!source) card.append(button("Remover teste adicional",()=>{entries.splice(entries.indexOf(get),1);siglas.delete(fields.sigla);card.remove();updateCount();}));
    list.append(card); updateCount();
  }
  for(const test of info.tests) add(test);
  apps[0].sigla.oninput=()=>{
    if(apps.length===1) for(const input of siglas) input.value=apps[0].sigla.value;
  };
  area.append(button("Adicionar teste sem registro individual",()=>add(null)),
    element("p","Valores iniciais do modelo V7.0 — indicadores binários em Não, mImp Moderado, mViab Limitada e mRisk Baixo. Revise os parâmetros e recalcule na calculadora."));
  const confirmation=element("label");
  const check=element("input"); check.type="checkbox"; check.required=true;
  confirmation.append(check," Conferi todos os testes, as aplicações e os parâmetros da régua.");
  area.append(confirmation);
  area.oninput=e=>{if(e.target!==check)check.checked=false;};
  submit.textContent="Baixar JSON da calculadora";
  return ()=>({...read(meta),apps:apps.map(read),entries:entries.map(get=>get()),confirmed:check.checked});
}
