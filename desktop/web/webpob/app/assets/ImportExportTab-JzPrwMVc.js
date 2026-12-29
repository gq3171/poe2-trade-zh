import{cy as ut,u as ye,cz as Mt,t as Qt,aN as Ft,cA as ht,cB as qt,cC as Wt,cD as Zt,aQ as Jt,b7 as xt,cE as Ht,cF as zt,cG as Ut,cH as Vt,cI as Xt}from"./index-XycHWvi9.js";import{j as e,r}from"./react-vendor-CycvGi9z.js";import{isWeGamePoe2ShareUrl as Kt,fetchWeGamePoe2BuildWithDiagnostics as Yt}from"./src-xHhEcDAr.js";import{i as ea}from"./maxrollPlannerImporter-C6SbM77S.js";import{f as ta,i as vt,a as De,e as aa}from"./poe2BuildPlanner-CJveVDdp.js";import{u as a,ax as gt,bc as Se,aD as ia,as as bt,at as sa,d as ft,bd as na,l as ra,be as la,t as H}from"./webpob-data-zIVqZUgS.js";import{i as oa,c as ma,f as da,a as ca,n as pa,d as ua,e as Ue,g as ha,h as xa}from"./referenceComparison-D_PJtZ0K.js";import{h as ga}from"./compareHandoff-DNpAnBmU.js";import{loadAndFetchMaxrollPoe2Planner as ba}from"./importMaxrollPlanner-B2uRJVqO.js";import{j as fa,s as Ae,D as Ye,n as Ie,w as Me,Y as Rt,V as ya,a9 as Sa,q as et,aa as Ia,h as yt,ab as ka,o as va,ac as Ra,ad as wa,b as Na,ae as Pa}from"./lucide-icons-CB6dRdDL.js";import"./pako-vendor-D5Xif4vV.js";import"./utils-vendor-DvHnlXAl.js";import"./configRelevance-D5mdODWV.js";import"./poe2RuneEditor-CYQXLu0u.js";import"./calcContext-CTi0vwX-.js";function wt(t){return{explanation:a(t,"GGG 的 PoE 2 角色接口需要 OAuth 2.1 登录。即使角色档案已公开，PoE 2 也不支持 PoE 1 的 /character-window/* 匿名查询，因此 WebPoB 网页无法通过账号名和角色名直接拉取。","GGG requires OAuth 2.1 sign-in for PoE 2 character data. Even public PoE 2 profiles are unavailable through the anonymous PoE 1 /character-window/* endpoints, so WebPoB cannot fetch them by account and character name.","GGG 的 PoE 2 角色介面需要 OAuth 2.1 登入。即使角色檔案已公開，PoE 2 也不支援 PoE 1 的 /character-window/* 匿名查詢，因此 WebPoB 網頁無法透過帳號和角色名稱直接擷取。"),options:[a(t,"在桌面版 PoB 2 中通过 OAuth 登录导入角色，导出 PoB 码或 pobb.in 分享链接，再粘贴到上方输入框。","Import the character via OAuth in desktop PoB 2, export a PoB code or pobb.in share link, then paste it in the main import box above.","在桌面版 PoB 2 中透過 OAuth 登入匯入角色，匯出 PoB 碼或 pobb.in 分享連結，再貼到上方輸入框。"),a(t,"打开 poe.ninja 的 PoE 2 角色详情页，点击「Copy PoB code」（复制 PoB 码），再粘贴到上方输入框。","Open the PoE 2 character page on poe.ninja, click “Copy PoB code”, and paste the code in the box above.","開啟 poe.ninja 的 PoE 2 角色詳情頁，點選「Copy PoB code」（複製 PoB 碼），再貼到上方輸入框。"),a(t,"将桌面版 PoB 2 的 poe_api_response.json 内容粘贴到下方「免代理直连」。","Paste the contents of desktop PoB 2’s poe_api_response.json in Zero-Proxy Mode below.","將桌面版 PoB 2 的 poe_api_response.json 內容貼到下方「免代理直連」。")]}}function Ea(t,s,l){const n=`HTTP ${t.passivesStatus}/${t.itemsStatus}`;switch(t.code){case"POE2_OAUTH_REQUIRED":{const{explanation:h,options:d}=wt(s);return{text:`${h} ${d.map((y,m)=>`${m+1}. ${y}`).join(" ")}`,openZeroProxy:!0}}case"RATE_LIMITED":{const h=t.retryAfterSeconds??0,d=h>0?a(s,`请等待约 ${h} 秒后重试，`,`Wait about ${h}s before retrying, `,`請等候約 ${h} 秒後重試，`):a(s,"请稍后重试，","Try again later, ","請稍後重試，");return{text:a(s,`官网返回 ${n}。HTTP 429 表示请求频率受限，与账号名或角色名的拼写无关。${d}或使用下方「免代理直连」导入 JSON。`,`The official site returned ${n}. HTTP 429 means the request was rate limited and is unrelated to account or character spelling. ${d}or use Zero-Proxy Mode below to import JSON.`,`官網回傳 ${n}。HTTP 429 表示請求頻率受限，與帳號或角色名稱的拼寫無關。${d}或使用下方「免代理直連」匯入 JSON。`),openZeroProxy:!0}}case"UPSTREAM_CHALLENGE":return{text:a(s,`官网返回 ${n}。HTTP 403 表示触发了官网的 Cloudflare 防机器人验证，公开档案也可能遇到这种情况。请在已登录官网的浏览器中打开下方「免代理直连」的官方 JSON 链接，完成验证后粘贴数据。`,`The official site returned ${n}. Its Cloudflare anti-bot check (HTTP 403) can also affect public profiles. Open the official JSON links under Zero-Proxy Mode in a browser signed into the official site, complete the verification, and paste the data.`,`官網回傳 ${n}。HTTP 403 表示觸發了官網的 Cloudflare 防機器人驗證，公開檔案也可能遇到這種情況。請在已登入官網的瀏覽器中開啟下方「免代理直連」的官方 JSON 連結，完成驗證後貼上資料。`),openZeroProxy:!0};case"TENCENT_AUTH_REQUIRED":return{text:l==="poe2"?a(s,"请将 WeGame 降临助手的 PoE 2 国服角色分享链接粘贴到上方输入框。","Paste the PoE 2 Tencent CN character share link from WeGame PoE 2 Helper in the main import box above.","請將 WeGame 降臨助手的 PoE 2 國服角色分享連結貼到上方輸入框。"):a(s,`腾讯国服官网返回 ${n}。即使档案公开，也需要先在浏览器登录 QQ，再使用下方「免代理直连」的链接复制 JSON 导入。`,`Tencent CN returned ${n}. Public profiles also require QQ sign-in. Sign in on the official site, then use the links under Zero-Proxy Mode to copy and import the JSON.`,`騰訊國服官網回傳 ${n}。即使檔案公開，也需要先在瀏覽器登入 QQ，再使用下方「免代理直連」的連結複製 JSON 匯入。`),openZeroProxy:!0};case"PROFILE_PRIVATE_OR_AUTH":return{text:a(s,`官网返回 ${n}。角色档案可能未公开，或需要登录才能查看。请检查官网隐私设置，或登录后使用下方「免代理直连」导入 JSON。`,`The official site returned ${n}. The profile may be private or require sign-in. Check the official privacy settings, or sign in and import JSON using Zero-Proxy Mode below.`,`官網回傳 ${n}。角色檔案可能未公開，或需要登入才能查看。請檢查官網的隱私設定，或登入後使用下方「免代理直連」匯入 JSON。`),openZeroProxy:!0};case"CHARACTER_NOT_FOUND":{const h=a(s,`官网返回 ${n}。未找到该账号或角色，请确认账号名（含 #编号）和角色名的拼写完全一致。`,`The official site returned ${n}. Account or character not found. Check the exact spelling of the account (including #tag) and character name.`,`官網回傳 ${n}。找不到該帳號或角色，請確認帳號（含 #編號）和角色名稱的拼寫完全相符。`),d=a(s," PoE 2 角色需要 OAuth 登录，无法通过 /character-window/ 查询。你也可以在上方粘贴 PoB 码导入。"," PoE 2 requires OAuth sign-in and cannot use /character-window/. You can also import a PoB code above."," PoE 2 角色需要 OAuth 登入，無法透過 /character-window/ 查詢。你也可以在上方貼上 PoB 碼匯入。");return{text:l==="poe2"?h+d:h,openZeroProxy:!1}}default:return{text:a(s,`官网返回 ${n}。在线拉取失败，请稍后重试或使用下方「免代理直连」导入 JSON。`,`The official site returned ${n}. Character fetch failed. Try again later or use Zero-Proxy Mode below to import JSON.`,`官網回傳 ${n}。線上擷取失敗，請稍後重試或使用下方「免代理直連」匯入 JSON。`),openZeroProxy:!0}}}const Ca="https://webpob.pages.dev",Aa="%USERPROFILE%\\Documents\\My Games\\Path of Exile 2\\BuildPlanner\\";function O(t){return typeof t=="number"&&Number.isFinite(t)?Math.max(0,t):Array.isArray(t)?t.length:0}function St(t){if(!t)return null;const s=t.trim();if(!s||s==="null")return null;try{const l=new URL(s);if((l.protocol==="http:"||l.protocol==="https:")&&l.origin&&l.origin!=="null")return l.origin}catch{}return null}function ja(t,s){const l=typeof window<"u"&&window.location?window.location.origin:void 0;return St(l)??St(t)??Ca}function Ba(t){const s=t==null?void 0:t.trim();return s?s.replace(/_/g,"."):""}function La(t,s){return Array.isArray(t)?t.map(l=>{if(typeof l=="string")return l.trim();if(l&&typeof l=="object"&&"message"in l){const n=l.message;if(typeof n=="string")return n.trim();if(n&&typeof n=="object"&&"en"in n&&"zh"in n)return ra(n,s).trim()}return""}).filter(Boolean):[]}function $a(t){const s=(t??"").trim().replace(/[\\/:*?"<>|]+/g,"_");return s?/\.build$/i.test(s)?s:`${s}.build`:"webpob-build.build"}function Ga(t,s,l={}){var x;const n=t.startsWith("\uFEFF")?t.slice(1):t,h=$a(s),d=new Blob([n],{type:"application/json;charset=utf-8"}),y=l.createObjectURL??(u=>URL.createObjectURL(u)),m=l.revokeObjectURL??(u=>URL.revokeObjectURL(u)),k=l.createAnchor??(()=>{if(typeof document>"u")throw new Error("Document is unavailable for file download");return document.createElement("a")}),I=l.appendAnchor??(u=>{typeof document<"u"&&document.body&&u instanceof Node&&document.body.appendChild(u)}),R=l.scheduleRevoke??((u,g)=>{setTimeout(u,g)}),p=y(d),c=k();c.href=p,c.download=h,c.style&&(c.style.display="none"),I(c);try{c.click()}finally{(x=c.remove)==null||x.call(c),R(()=>m(p),1e3)}return{filename:h,blob:d,url:p}}function It(t,s,l,n){const h=O(t.passiveCount),d=O(t.skippedPassives),y=O(t.skillCount),m=O(t.supportCount),k=O(t.skippedGems),I=O(t.slotCount),R=[],p=[],c=[];d>0&&(R.push(`${d} 点天赋`),p.push(`${d} 點天賦`),c.push(`${d} passive${d===1?"":"s"}`)),k>0&&(R.push(`${k} 颗宝石`),p.push(`${k} 顆寶石`),c.push(`${k} gem${k===1?"":"s"}`));const x=R.length>0?`（跳过 ${R.join("、")}）`:"",u=p.length>0?`（略過 ${p.join("、")}）`:"",g=c.length>0?` (skipped ${c.join(", ")})`:"",B=(n==null?void 0:n.trim())||".build";return l==="copy"?a(s,`已复制 .build JSON：${h} 点天赋 · ${y} 组技能（${m} 颗辅助）· ${I} 个装备槽位提示${x}`,`Copied .build JSON: ${h} passives · ${y} skills (${m} supports) · ${I} gear hints${g}`,`已複製 .build JSON：${h} 點天賦 · ${y} 組技能（${m} 顆輔助）· ${I} 個裝備欄位提示${u}`):a(s,`已导出 ${B}：${h} 点天赋 · ${y} 组技能（${m} 颗辅助）· ${I} 个装备槽位提示${x}`,`Exported ${B}: ${h} passives · ${y} skills (${m} supports) · ${I} gear hints${g}`,`已匯出 ${B}：${h} 點天賦 · ${y} 組技能（${m} 顆輔助）· ${I} 個裝備欄位提示${u}`)}function Qe(t,s,l){const n=t.trim()||a(l,"未命名构筑","Untitled Build","未命名流派"),h=Ba(s.treeVersion),d=O(s.matchedPassives),y=O(s.skippedPassives),m=O(s.matchedSkills),k=O(s.matchedSupports),I=O(s.skippedGems),R=O(s.equippedUniqueCount),p=O(s.socketedJewelCount),c=O(s.slotHintCount),x=[],u=[],g=[];return h&&(x.push(`天赋树 ${h}`),u.push(`天賦樹 ${h}`),g.push(`Tree ${h}`)),x.push(`${d} 点天赋`),u.push(`${d} 點天賦`),g.push(`${d} passives`),x.push(`${m} 组技能 / ${k} 颗辅助`),u.push(`${m} 組技能 / ${k} 顆輔助`),g.push(`${m} skills / ${k} supports`),R>0&&(x.push(`${R} 件传奇装备`),u.push(`${R} 件傳奇裝備`),g.push(`${R} unique${R===1?"":"s"}`)),p>0&&(x.push(`${p} 颗珠宝`),u.push(`${p} 顆珠寶`),g.push(`${p} jewel${p===1?"":"s"}`)),c>0&&(x.push(`${c} 条装备提示`),u.push(`${c} 條裝備提示`),g.push(`${c} slot hint${c===1?"":"s"}`)),y>0&&(x.push(`跳过 ${y} 点未匹配天赋`),u.push(`略過 ${y} 點未匹配天賦`),g.push(`${y} skipped passive${y===1?"":"s"}`)),I>0&&(x.push(`跳过 ${I} 颗未识别宝石`),u.push(`略過 ${I} 顆未識別寶石`),g.push(`${I} skipped gem${I===1?"":"s"}`)),a(l,`已导入游戏内 BD 规划器：${n}（${x.join(" · ")}）`,`Imported In-Game Build Planner: ${n} (${g.join(" · ")})`,`已匯入遊戲內 BD 規劃器：${n}（${u.join(" · ")}）`)}function Ta(t){return{summary:a(t,"如何在 PoE 2 游戏中使用 .build 文件？（国服 / 国际服通用）","How to use .build files in Path of Exile 2 (International & CN clients)","如何在 PoE 2 遊戲中使用 .build 檔案？（國服 / 國際服通用）"),folderLabel:a(t,"放置目录（国服与国际服路径一致）：","Planner folder (same on International & CN clients):","放置目錄（國服與國際服路徑一致）："),folderDisplayPath:a(t,"我的文档\\My Games\\Path of Exile 2\\BuildPlanner\\","Documents\\My Games\\Path of Exile 2\\BuildPlanner\\","文件\\My Games\\Path of Exile 2\\BuildPlanner\\"),folderEnvPath:Aa,steps:[a(t,"将导出的 .build 文件放入上述目录（如目录尚未创建可手动新建，也可在资源管理器地址栏直接粘贴下方快捷路径直达）。","Place the exported .build file into the folder above (create the folder if it does not exist yet, or paste the quick path below into File Explorer).","將匯出的 .build 檔案放入上述目錄（若目錄尚未建立可手動新增，也可在檔案總管網址列直接貼上下方快捷路徑直達）。"),a(t,"在游戏内重新打开天赋树（快捷键 P），点击左上角「BD规划器」下拉菜单选择该构筑，即可在天赋树上高亮指引规划路线。",'Reopen the Passive Tree (P) in-game and select the build from the top-left "Build Planner" dropdown to highlight planned passive nodes.',"在遊戲內重新開啟天賦樹（快速鍵 P），點擊左上角「BD規劃器」下拉選單選擇該流派，即可在天賦樹上高亮指引規劃路線。"),a(t,"宝石切割界面会自动筛选并标记推荐技能与辅助宝石；打开背包（I）时，装备、药剂与护符槽位也会显示蓝色书签提示。","Gemcutting automatically filters recommended skill and support gems, and your Inventory (I) highlights gear, flask, and charm slots with blue bookmark hints.","寶石切割介面會自動篩選並標記推薦技能與輔助寶石；開啟背包（I）時，裝備、藥劑與護符欄位也會顯示藍色書籤提示。")]}}function Ve(t,s,l){if(l==="copy")return a(s,"复制 .build JSON 失败，请检查浏览器剪贴板权限或直接下载 .build 文件。","Failed to copy .build JSON. Check browser clipboard permissions or download the .build file directly.","複製 .build JSON 失敗，請檢查瀏覽器剪貼簿權限或直接下載 .build 檔案。");const n=t instanceof Error?t.message.trim():"";return l==="import"?t instanceof SyntaxError||/Unexpected token|Unexpected end|Bad control character|Expected property name|JSON\.parse/i.test(n)?a(s,"导入 .build 失败：文件内容不是有效的 JSON 格式，请确认选择了未损坏的 PoE 2 .build 文件。","Failed to import .build: file is not valid JSON. Check that you selected an intact PoE 2 .build file.","匯入 .build 失敗：檔案內容不是有效的 JSON 格式，請確認選擇了未損壞的 PoE 2 .build 檔案。"):a(s,"导入 .build 失败：无法识别该文件，请确认选择了有效的 PoE 2 游戏内 BD 规划器 .build 文件。",`Failed to import .build${n?`: ${n}`:". Check that you selected a valid PoE 2 Build Planner .build file."}`,"匯入 .build 失敗：無法識別該檔案，請確認選擇了有效的 PoE 2 遊戲內 BD 規劃器 .build 檔案。"):a(s,"导出 .build 失败，请确认 PoE 2 官方数据已加载完成并稍后重试。",`Failed to export .build${n?`: ${n}`:". Please ensure PoE 2 data is loaded and try again."}`,"匯出 .build 失敗，請確認 PoE 2 官方資料已載入完成並稍後重試。")}function tt({skippedGems:t,locale:s,testId:l,game:n,planner:h=!1}){return t.length===0?null:e.jsxs("div",{role:"status","data-testid":l,className:"min-w-0 max-w-full rounded border border-amber-400/40 bg-amber-500/10 p-3 text-xs text-amber-200 break-words [overflow-wrap:anywhere]",children:[e.jsx("p",{children:t.some(d=>d.itemGrantIssue)?a(s,"部分技能或辅助宝石未能导入","Some skills or supports could not be imported","部分技能或輔助寶石未能匯入"):a(s,`导入成功，但跳过了 ${t.length} 颗无法识别的宝石：`,`Import succeeded, but ${t.length} unrecognized gem${t.length===1?" was":"s were"} skipped:`,`匯入成功，但略過了 ${t.length} 顆無法識別的寶石：`)}),e.jsx("ul",{className:"mt-1 list-disc ps-4 space-y-1",children:t.map((d,y)=>{const m=d.skippedSupportCount??0;if(d.itemGrantIssue){const I=`${m} support${m===1?"":"s"}`,R=d.itemGrantIssue==="ambiguous"?a(s,`多件装备赋予同一技能，已保留各自的技能，跳过了 ${m} 颗无法确定归属的辅助宝石。`,`Multiple items grant this skill. Each grant was kept. Skipped ${I} because the granting item was unclear.`,`多件裝備賦予同一技能，已保留各自的技能，略過了 ${m} 顆無法確定歸屬的輔助寶石。`):a(s,`找不到赋予此技能的装备，已跳过该技能及 ${m} 颗辅助宝石。`,`No equipped item grants this skill. Skipped the skill and ${I}.`,`找不到賦予此技能的裝備，已略過該技能及 ${m} 顆輔助寶石。`);return e.jsxs("li",{children:[ut(d,s,n)," — ",R]},y)}const k=d.kind==="active"&&m>0?a(s,`（含 ${m} 颗已镶嵌辅助宝石）`,` (and ${m} socketed support${m===1?"":"s"})`,`（含 ${m} 顆已鑲嵌輔助寶石）`):"";return e.jsxs("li",{children:[ut(d,s,n,h),k]},y)})})]})}const Nt={gold:"#e8c468",red:"#f87171",blue:"#7dd3fc",orange:"#fb923c",grey:"#a1a1aa",silver:"#d4d4d8",white:"#f4f4f5",green:"#4ade80",cyan:"#22d3ee",yellow:"#fde047",purple:"#c084fc",pink:"#f9a8d4"};function Pt({text:t}){return e.jsx("div",{className:"min-w-0 whitespace-pre-wrap text-xs leading-relaxed text-zinc-200 [overflow-wrap:anywhere]",children:la(t).map(({text:s,color:l,bold:n},h)=>e.jsx("span",{style:{color:l&&(Nt[l]??l),fontWeight:n?700:void 0},children:s},h))})}function Et(t){return[{tag:"red",label:a(t,"【必选】","[Must-Have]","【必選】")},{tag:"gold",label:a(t,"【可妥协】","[Flexible]","【可妥協】")},{tag:"blue",label:a(t,"【平替】","[Budget Swap]","【平替】")}]}function _a(t){return Et(t).map(({tag:s,label:l})=>`<${s}>{${l}}${t==="en"?" ":""}`).join(`
`)}function Ct({locale:t,kind:s,label:l,value:n,onChange:h}){const d=r.useRef(null),y=r.useId(),m=s==="slot-note",k=m?Math.min(ia,Math.max(bt,n.length)):bt,I=Et(t);m||I.push({tag:"b",label:a(t,"加粗","Bold","粗體")});function R(p,c,x){const u=d.current;if(!u)return;const{selectionStart:g,selectionEnd:B}=u,W=n.slice(g,B),ie=x??(p==="b"&&W?`<b>{${W}}`:`<${p}>{${c}}`);n.length+ie.length-(B-g)>k||(u.setRangeText(ie,g,B,"end"),u.focus(),h(u.value))}return e.jsxs("div",{className:"min-w-0 space-y-1.5",children:[e.jsxs("div",{className:"flex flex-wrap items-center justify-between gap-1",children:[e.jsx("label",{htmlFor:y,className:"text-[11px] font-medium text-zinc-300",children:l}),e.jsxs("span",{className:"text-[10px] tabular-nums text-zinc-400",children:[n.length," / ",k]})]}),e.jsxs("div",{className:"flex flex-wrap items-center gap-1",children:[I.map(({tag:p,label:c})=>e.jsx("button",{type:"button",className:"cursor-pointer rounded border border-white/10 bg-white/5 px-1.5 py-1 text-[11px] font-semibold hover:bg-white/10",style:{color:Nt[p]},onClick:()=>R(p,c),children:c},p)),m&&e.jsx("button",{type:"button","data-testid":"poe2-build-planner-insert-template",onClick:()=>R("","",_a(t)),className:"cursor-pointer rounded border border-cyan-400/30 bg-cyan-500/10 px-2 py-1 text-[11px] text-cyan-200 hover:bg-cyan-500/20",children:a(t,"插入妥协模板","Insert trade-off template","插入妥協範本")})]}),e.jsx("textarea",{id:y,ref:d,"data-testid":`poe2-build-planner-${s}-input`,className:"pob-input block w-full min-w-0 resize-y rounded px-2.5 py-2 text-xs leading-relaxed",rows:m?5:3,maxLength:k,value:n,onChange:p=>h(p.target.value),placeholder:m?a(t,"例：优先补足抗性，再追求高生命值","Prioritize capped resistances, then look for high life.","例：優先補足抗性，再追求高生命值"):a(t,"例：核心思路、开荒到终局过渡、抗性与属性达标线…","Describe the core strategy, leveling path, and resistance or attribute targets…","例：核心思路、拓荒到終局過渡、抗性與屬性門檻…")}),m&&e.jsx("button",{type:"button","data-testid":"poe2-build-planner-slot-note-clear",disabled:!n,onClick:()=>h(""),className:"cursor-pointer text-[11px] text-zinc-400 hover:text-rose-300 disabled:cursor-default disabled:opacity-50",children:a(t,"清空此部位备注","Clear this note","清除此部位備註")})]})}function At({locale:t,kind:s,text:l}){return e.jsxs("div",{"data-testid":`poe2-build-planner-${s}-preview`,className:"min-w-0 rounded border border-[#594629] bg-[#090908] px-3 py-2 shadow-inner",children:[e.jsx("p",{className:"mb-1.5 border-b border-[#594629]/70 pb-1 text-[10px] font-semibold tracking-wide text-[#e8c468]",children:a(t,"游戏内预览","In-game preview","遊戲內預覽")}),l?e.jsx(Pt,{text:l}):e.jsx("p",{className:"text-xs text-zinc-500",children:a(t,"输入备注即可预览","Type a note to preview it here.","輸入備註即可預覽")})]})}function Xe(t,s){const l=t.equipped[s];return l?t.items[l]:void 0}function Oa({locale:t,build:s,notes:l,onChange:n}){const h=r.useId(),d=Se.filter(b=>{var M;return!!((M=l[b])!=null&&M.text.trim())}),[y,m]=r.useState(),[k,I]=r.useState(),[R,p]=r.useState("prepend");r.useEffect(()=>{m(void 0),I(void 0),p("prepend")},[s.id]);const c=y??d.length>0,x=k??d[0]??Se.find(b=>Xe(s,b))??"Weapon 1",u=l[x],g=u?u.mode??"prepend":R,B=Xe(s,x),W=B?ta(B,t):void 0,ie=sa(W,u),me={prepend:a(t,"备注置顶 + 装备词缀","Note above item mods","備註置頂 + 裝備詞綴"),append:a(t,"装备词缀 + 备注置底","Note below item mods","裝備詞綴 + 備註置底"),replace:a(t,"仅显示自定义备注","Custom note only","僅顯示自訂備註")},D=[{label:a(t,"核心装备","Core gear","核心裝備"),slots:Se.slice(0,11)},{label:a(t,"药剂与咒符","Flasks & charms","藥劑與護符"),slots:Se.slice(11,19)},{label:a(t,"备用武器组 2 / 3","Swap weapon sets II / III","備用武器組 2 / 3"),slots:Se.slice(19)}];function w(b,M){m(!0),I(x),p("prepend"),n(x,b?{text:b,...M==="prepend"?{}:{mode:M}}:null)}return e.jsxs("section",{"data-testid":"poe2-build-planner-slot-notes-section",className:"min-w-0 rounded-lg border border-[#293348] bg-[#0b0e15]",children:[e.jsxs("button",{type:"button","data-testid":"poe2-build-planner-slot-notes-toggle","aria-expanded":c,"aria-controls":h,onClick:()=>m(!c),className:"flex w-full cursor-pointer items-center gap-2 rounded-lg px-3 py-2.5 text-left text-xs font-semibold text-cyan-200 hover:bg-cyan-500/5",children:[e.jsx(Sa,{className:"size-4 shrink-0"}),e.jsxs("span",{className:"flex min-w-0 flex-1 flex-wrap items-center gap-1.5",children:[a(t,"逐装备备注","Gear notes by slot","逐裝備備註"),e.jsx("span",{className:"rounded-full bg-amber-400/10 px-2 py-0.5 text-[10px] text-amber-200",children:a(t,`已写 ${d.length} 个部位`,`${d.length} slot${d.length===1?"":"s"} annotated`,`已寫 ${d.length} 個部位`)})]}),e.jsx(et,{className:`size-4 shrink-0 motion-safe:transition-transform ${c?"rotate-180":""}`})]}),e.jsx("div",{id:h,inert:!c,className:`grid motion-safe:transition-[grid-template-rows] ${c?"grid-rows-[1fr]":"grid-rows-[0fr]"}`,children:e.jsx("div",{className:"min-h-0 min-w-0 overflow-hidden",children:e.jsxs("div",{className:"space-y-3 px-3 pb-3",children:[D.map(({label:b,slots:M})=>e.jsxs("div",{className:"space-y-1",children:[e.jsx("h4",{className:"text-[10px] font-medium text-zinc-400",children:b}),e.jsx("div",{className:"flex flex-wrap gap-1",children:M.map(Z=>{var re;return e.jsxs("button",{type:"button","data-testid":`poe2-build-planner-slot-tab-${Z.toLowerCase().replaceAll(" ","-")}`,"aria-pressed":x===Z,onClick:()=>{I(Z),p("prepend")},className:"inline-flex max-w-full cursor-pointer items-center gap-1 rounded-full border border-zinc-700 px-2 py-1 text-[11px] text-zinc-300 hover:border-cyan-300/50 aria-pressed:border-cyan-400/60 aria-pressed:bg-cyan-400/15 aria-pressed:text-cyan-100",children:[Xe(s,Z)&&e.jsxs(e.Fragment,{children:[e.jsx(Ie,{className:"size-3 shrink-0 text-emerald-300"}),e.jsx("span",{className:"sr-only",children:a(t,"已装备","Equipped","已裝備")})]}),ft(t,Z),((re=l[Z])==null?void 0:re.text.trim())&&e.jsx("span",{className:"size-1.5 shrink-0 rounded-full bg-amber-300",children:e.jsx("span",{className:"sr-only",children:a(t,"已有备注","Has a note","已有備註")})})]},Z)})})]},b)),e.jsxs("div",{"data-testid":"poe2-build-planner-slot-editor",className:"min-w-0 space-y-2 border-t border-zinc-800 pt-3",children:[e.jsxs("div",{className:"flex flex-wrap items-baseline gap-x-2 gap-y-1 text-xs text-zinc-400 [overflow-wrap:anywhere]",children:[e.jsx("strong",{className:"text-cyan-200",children:ft(t,x)}),W?e.jsx(Pt,{text:W.split(`
`,1)[0]}):a(t,"当前未装备 · 导出 .build 时仍会显示此部位备注","Empty slot · Its note will still appear in the .build file.","目前未裝備 · 匯出 .build 時仍會顯示此部位備註")]}),B&&e.jsx("div",{className:"flex flex-wrap gap-1",children:na.map(b=>e.jsx("button",{type:"button","data-testid":`poe2-build-planner-slot-mode-${b}`,"aria-pressed":g===b,onClick:()=>u?w(u.text,b):p(b),className:"cursor-pointer rounded border border-zinc-700 px-2 py-1.5 text-[11px] text-zinc-300 hover:border-cyan-300/50 aria-pressed:border-cyan-400/60 aria-pressed:bg-cyan-400/15 aria-pressed:text-cyan-100",children:me[b]},b))}),e.jsxs("div",{className:"grid min-w-0 grid-cols-1 items-start gap-3 lg:grid-cols-2",children:[e.jsx(Ct,{kind:"slot-note",locale:t,label:a(t,"部位备注","Slot note","部位備註"),value:(u==null?void 0:u.text)??"",onChange:b=>w(b,g)},x),e.jsx(At,{locale:t,kind:"slot",text:ie})]})]})]})})})]})}function Da({locale:t,build:s,shareUrl:l,onUpdatePlannerMeta:n,onSetPlannerSlotNote:h,onImportBuild:d,ensurePoe2DataReady:y}){var F,ve,ne,$e,Y,Ge,he,Re;const[m,k]=r.useState(((F=s.poe2Planner)==null?void 0:F.name)??s.name),[I,R]=r.useState(((ve=s.poe2Planner)==null?void 0:ve.author)??""),[p,c]=r.useState(((ne=s.poe2Planner)==null?void 0:ne.description)??""),[x,u]=r.useState((($e=s.poe2Planner)==null?void 0:$e.slotNotes)??{}),g=r.useRef(null),[B,W]=r.useState(!0),[ie,me]=r.useState(!0),[D,w]=r.useState(null),[b,M]=r.useState(!1),[Z,re]=r.useState(!1),[_,Q]=r.useState(null),[z,G]=r.useState([]),[$,se]=r.useState([]),[ke,ue]=r.useState("import"),X=r.useRef(null),T=r.useRef(null),de=r.useRef(null),K=r.useRef(null);if(r.useEffect(()=>{var P,q;const o=((P=g.current)==null?void 0:P.matches(":focus"))&&g.current.value==="";k(((q=s.poe2Planner)==null?void 0:q.name)??(o?"":s.name))},[s.id,s.name,(Y=s.poe2Planner)==null?void 0:Y.name]),r.useEffect(()=>{var o,P;R(((o=s.poe2Planner)==null?void 0:o.author)??""),c(((P=s.poe2Planner)==null?void 0:P.description)??"")},[s.id,(Ge=s.poe2Planner)==null?void 0:Ge.author,(he=s.poe2Planner)==null?void 0:he.description]),r.useEffect(()=>{var o;u(((o=s.poe2Planner)==null?void 0:o.slotNotes)??{})},[s.id,(Re=s.poe2Planner)==null?void 0:Re.slotNotes]),r.useEffect(()=>()=>{de.current&&clearTimeout(de.current),K.current&&clearTimeout(K.current)},[]),s.game!=="poe2")return null;const U=Ta(t),je=()=>({name:m.trim()||s.name.trim()||void 0,author:I.trim(),description:p,slotNotes:x,link:ie?ja(l):void 0,includeItemHints:B,locale:t}),ce=()=>aa({...s,poe2Planner:{name:m,author:I,description:p,slotNotes:x}},je()),Be=async()=>{if(T.current===null){T.current="export",w("export"),Q(null),G([]),se([]);try{await y(s.tree.treeVersion||"latest");const o=ce(),{filename:P}=Ga(o.json,o.filename);se(o.warnings),ue("export"),Q({ok:!0,text:It(o.stats,t,"download",P)})}catch(o){Q({ok:!1,text:Ve(o,t,"export")})}finally{T.current=null,w(null)}}},Fe=async()=>{if(T.current===null){T.current="copy",w("copy"),Q(null),G([]),se([]);try{await y(s.tree.treeVersion||"latest");const o=ce();await navigator.clipboard.writeText(o.json),se(o.warnings),ue("export"),M(!0),de.current&&clearTimeout(de.current),de.current=setTimeout(()=>M(!1),1800),Q({ok:!0,text:It(o.stats,t,"copy",o.filename)})}catch(o){Q({ok:!1,text:Ve(o,t,"copy")})}finally{T.current=null,w(null)}}},Le=async()=>{try{await navigator.clipboard.writeText(U.folderEnvPath),re(!0),K.current&&clearTimeout(K.current),K.current=setTimeout(()=>re(!1),1800)}catch{}},qe=async o=>{var we,Te,Ne,ee,J;const P=o.currentTarget,q=(we=P.files)==null?void 0:we[0];if(P.value="",!(!q||T.current!==null)){T.current="import",w("import"),Q(null),G([]),se([]);try{const le=await q.text(),xe=le.replace(/^\uFEFF/,"").trim();if(!xe){Q({ok:!1,text:a(t,"所选 .build 文件为空，请重新选择有效的 PoE 2 规划器文件。","The selected .build file is empty. Please choose a valid PoE 2 planner file.","所選 .build 檔案為空，請重新選擇有效的 PoE 2 規劃器檔案。")});return}if(JSON.parse(xe),!vt(le))throw new Error("Unrecognized PoE 2 BuildPlanner (.build) file structure.");await y("latest");let L=De(le,{locale:t});if(L.diagnostics.skippedPassives.length>0&&(await y("0_5"),L=De(le,{locale:t})),await d(L.build)===!1){Q({ok:!1,text:a(t,"未能替换当前构筑（本地草稿备份失败或操作已取消），当前构筑与规划器备注保持不变。","Could not replace the current build (local draft backup failed or import was cancelled). Your current build and planner notes were kept intact.","未能替換目前流派（本機草稿備份失敗或操作已取消），目前流派與規劃器備註維持不變。")});return}k(((Te=L.build.poe2Planner)==null?void 0:Te.name)??L.build.name),R(((Ne=L.build.poe2Planner)==null?void 0:Ne.author)??""),c(((ee=L.build.poe2Planner)==null?void 0:ee.description)??""),u(((J=L.build.poe2Planner)==null?void 0:J.slotNotes)??{}),G(Array.isArray(L.diagnostics.skippedGems)?L.diagnostics.skippedGems:[]),se(L.diagnostics.warnings),ue("import"),Q({ok:!0,text:Qe(L.build.name,L.diagnostics,t),plannerSummary:{name:L.build.name,diagnostics:L.diagnostics}})}catch(le){Q({ok:!1,text:Ve(le,t,"import")})}finally{T.current=null,w(null)}}};return e.jsxs("div",{"data-testid":"poe2-build-planner-panel",className:"pob-panel rounded-lg p-4 space-y-3 min-w-0 max-w-full",children:[e.jsxs("div",{className:"flex flex-wrap items-center justify-between gap-2 min-w-0",children:[e.jsxs("h3",{className:"text-xs font-bold text-cyan-300 flex items-center gap-1.5 min-w-0",children:[e.jsx(fa,{className:"w-4 h-4 shrink-0"}),e.jsx("span",{className:"break-words [overflow-wrap:anywhere]",children:a(t,"PoE 2 游戏内 BD 规划器 (.build)","PoE 2 In-Game Build Planner (.build)","PoE 2 遊戲內 BD 規劃器 (.build)")})]}),e.jsx("span",{className:"text-[11px] px-2 py-0.5 rounded bg-cyan-500/15 border border-cyan-500/35 text-cyan-200 break-words [overflow-wrap:anywhere]",children:a(t,"支持双向导出 / 导入 · 国服与国际服通用","Export & Import · International & CN clients","支援雙向匯出 / 匯入 · 國服與國際服通用")})]}),e.jsxs("div",{className:"grid grid-cols-1 sm:grid-cols-2 gap-2.5 min-w-0",children:[e.jsxs("label",{className:"block space-y-1 min-w-0",children:[e.jsx("span",{className:"block text-[11px] font-medium text-zinc-300",children:a(t,"游戏内构筑名称","In-Game Build Name","遊戲內流派名稱")}),e.jsx("input",{type:"text","data-testid":"poe2-build-planner-name-input",ref:g,maxLength:gt,value:m,onChange:o=>{k(o.target.value),n==null||n({name:o.target.value})},onBlur:()=>{m||k(s.name)},placeholder:s.name||a(t,"输入简短构筑名称","Enter a concise build name","輸入簡短流派名稱"),className:"pob-input w-full min-w-0 rounded px-2.5 py-1.5 text-xs"}),e.jsx("span",{className:"block text-[10px] text-zinc-400 break-words [overflow-wrap:anywhere]",children:a(t,"游戏内下拉列表展示此名称，建议简短清晰","Shown in the in-game dropdown; concise names read best","遊戲內下拉選單顯示此名稱，建議簡短清晰")})]}),e.jsxs("label",{className:"block space-y-1 min-w-0",children:[e.jsx("span",{className:"block text-[11px] font-medium text-zinc-300",children:a(t,"作者（可选）","Author (optional)","作者（選填）")}),e.jsx("input",{type:"text","data-testid":"poe2-build-planner-author-input",maxLength:gt,value:I,onChange:o=>{R(o.target.value),n==null||n({author:o.target.value})},placeholder:a(t,"可选，如角色名或社区署名","Optional (e.g. your handle)","選填，如角色名或社群署名"),className:"pob-input w-full min-w-0 rounded px-2.5 py-1.5 text-xs"})]})]}),e.jsx(Ct,{kind:"description",locale:t,label:a(t,"构筑说明（游戏内规划器简介，可选）","Build Description (In-Game Overview, optional)","流派說明（遊戲內規劃器簡介，選填）"),value:p,onChange:o=>{c(o),n==null||n({description:o})}}),p.trim()&&e.jsx(At,{locale:t,kind:"description",text:p}),e.jsx(Oa,{locale:t,build:s,notes:x,onChange:(o,P)=>{const q={...x};P?q[o]=P:delete q[o],u(q),h==null||h(o,P)}}),!B&&Se.some(o=>{var P;return!!((P=x[o])!=null&&P.text.trim())})&&e.jsx("p",{role:"status",className:"text-[11px] text-amber-300",children:a(t,"未勾选槽位提示，导出时将跳过逐装备备注。","Slot hints are off. Gear notes will be skipped on export.","未勾選欄位提示，匯出時將略過逐裝備備註。")}),e.jsxs("div",{className:"flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-zinc-300 min-w-0",children:[e.jsxs("label",{className:"inline-flex items-start gap-2 cursor-pointer min-w-0 max-w-full break-words [overflow-wrap:anywhere]",children:[e.jsx("input",{type:"checkbox","data-testid":"poe2-build-planner-include-items",checked:B,onChange:o=>W(o.target.checked),className:"mt-0.5 shrink-0 accent-cyan-400 cursor-pointer"}),e.jsx("span",{children:a(t,"包含装备 / 药剂 / 咒符槽位提示与备注","Include gear, flask & charm slot hints & notes","包含裝備 / 藥劑 / 護符欄位提示與備註")})]}),e.jsxs("label",{className:"inline-flex items-start gap-2 cursor-pointer min-w-0 max-w-full break-words [overflow-wrap:anywhere]",children:[e.jsx("input",{type:"checkbox","data-testid":"poe2-build-planner-embed-link",checked:ie,onChange:o=>me(o.target.checked),className:"mt-0.5 shrink-0 accent-cyan-400 cursor-pointer"}),e.jsx("span",{children:a(t,"附带 WebPoB 网页链接（游戏内可点击直达）","Embed WebPoB link (opens cleanly in-game)","附帶 WebPoB 網頁連結（遊戲內可點擊直達）")})]})]}),e.jsxs("div",{className:"flex flex-wrap items-center gap-2 min-w-0",children:[e.jsxs("button",{type:"button","data-testid":"poe2-build-planner-export-btn",disabled:D!==null,onClick:()=>void Be(),className:"inline-flex items-center gap-1.5 px-3.5 py-1.5 rounded text-xs font-semibold bg-cyan-500/20 hover:bg-cyan-500/30 text-cyan-100 border border-cyan-400/50 cursor-pointer disabled:opacity-50",children:[D==="export"?e.jsx(Ae,{className:"w-3.5 h-3.5 animate-spin shrink-0"}):e.jsx(Ye,{className:"w-3.5 h-3.5 shrink-0"}),D==="export"?a(t,"正在导出...","Exporting...","正在匯出..."):a(t,"导出 .build 文件","Export .build File","匯出 .build 檔案")]}),e.jsxs("button",{type:"button","data-testid":"poe2-build-planner-copy-btn",disabled:D!==null,onClick:()=>void Fe(),className:"inline-flex items-center gap-1.5 px-3 py-1.5 rounded text-xs font-semibold bg-sky-500/15 hover:bg-sky-500/25 text-sky-200 border border-sky-500/40 cursor-pointer disabled:opacity-50",children:[D==="copy"?e.jsx(Ae,{className:"w-3.5 h-3.5 animate-spin shrink-0"}):b?e.jsx(Ie,{className:"w-3.5 h-3.5 text-emerald-300 shrink-0"}):e.jsx(Me,{className:"w-3.5 h-3.5 shrink-0"}),b?a(t,"已复制 JSON","Copied JSON","已複製 JSON"):a(t,"复制 .build JSON","Copy .build JSON","複製 .build JSON")]}),e.jsxs("button",{type:"button","data-testid":"poe2-build-planner-import-btn",disabled:D!==null,onClick:()=>{var o;T.current===null&&((o=X.current)==null||o.click())},className:"inline-flex items-center gap-1.5 px-3 py-1.5 rounded text-xs font-semibold bg-emerald-500/20 hover:bg-emerald-500/30 text-emerald-200 border border-emerald-400/50 cursor-pointer disabled:opacity-50",children:[D==="import"?e.jsx(Ae,{className:"w-3.5 h-3.5 animate-spin shrink-0"}):e.jsx(Rt,{className:"w-3.5 h-3.5 shrink-0"}),D==="import"?a(t,"正在导入...","Importing...","正在匯入..."):a(t,"导入 .build 文件","Import .build File","匯入 .build 檔案")]}),e.jsx("input",{ref:X,type:"file",accept:".build,.json,application/json","data-testid":"poe2-build-planner-file-input",onChange:o=>void qe(o),className:"hidden"})]}),_&&e.jsx("div",{role:"status","data-testid":"poe2-build-planner-status",className:`min-w-0 max-w-full rounded border px-3 py-2 text-xs break-words [overflow-wrap:anywhere] ${_.ok?"border-emerald-500/40 bg-emerald-500/10 text-emerald-200":"border-rose-500/40 bg-rose-500/10 text-rose-200"}`,children:_.plannerSummary?Qe(_.plannerSummary.name,_.plannerSummary.diagnostics,t):_.text}),(_==null?void 0:_.ok)&&$.length>0&&e.jsxs("div",{"data-testid":"poe2-build-planner-warnings",role:"status",className:"min-w-0 max-w-full rounded border border-amber-400/40 bg-amber-500/10 p-3 text-xs text-amber-200 break-words [overflow-wrap:anywhere]",children:[e.jsx("p",{className:"font-semibold",children:ke==="export"?a(t,"导出提示：","Export notices:","匯出提示："):a(t,"导入提示：","Import notices:","匯入提示：")}),e.jsx("ul",{className:"mt-1 list-disc ps-4 space-y-1",children:La($,t).map((o,P)=>e.jsx("li",{children:o},P))})]}),(_==null?void 0:_.ok)&&e.jsx(tt,{game:"poe2",planner:!0,skippedGems:z,locale:t}),e.jsxs("details",{"data-testid":"poe2-build-planner-guide",className:"rounded bg-[#0b0e15] border border-[#22283a] p-3 space-y-2 min-w-0 max-w-full",children:[e.jsxs("summary",{className:"text-[11px] font-semibold text-zinc-300 cursor-pointer break-words [overflow-wrap:anywhere]",children:[e.jsx(ya,{className:"w-3.5 h-3.5 text-cyan-300 inline-block me-1.5 -mt-0.5 shrink-0"}),U.summary]}),e.jsxs("div",{className:"pt-2 space-y-2 min-w-0",children:[e.jsxs("div",{className:"space-y-1 min-w-0",children:[e.jsx("p",{className:"text-[11px] text-zinc-400 break-words [overflow-wrap:anywhere]",children:U.folderLabel}),e.jsx("code",{className:"block w-full min-w-0 max-w-full rounded bg-[#07090f] border border-[#1f2637] px-2.5 py-1.5 text-[11px] font-mono text-cyan-200 break-all",children:U.folderDisplayPath}),e.jsxs("div",{className:"flex flex-wrap items-center gap-2 pt-0.5 min-w-0",children:[e.jsx("code",{className:"flex-1 min-w-0 max-w-full rounded bg-[#07090f] border border-[#1f2637] px-2.5 py-1 text-[10px] font-mono text-zinc-300 break-all",children:U.folderEnvPath}),e.jsxs("button",{type:"button",onClick:()=>void Le(),className:"inline-flex items-center gap-1 px-2 py-1 rounded text-[10px] font-semibold bg-cyan-500/15 hover:bg-cyan-500/25 text-cyan-200 border border-cyan-500/35 cursor-pointer shrink-0",children:[Z?e.jsx(Ie,{className:"w-3 h-3 text-emerald-300"}):e.jsx(Me,{className:"w-3 h-3"}),Z?a(t,"已复制路径","Copied","已複製路徑"):a(t,"复制快捷路径","Copy Path","複製快捷路徑")]})]})]}),e.jsx("ol",{className:"list-decimal ps-5 space-y-1.5 text-[11px] text-zinc-300 leading-relaxed break-words [overflow-wrap:anywhere]",children:U.steps.map((o,P)=>e.jsx("li",{children:o},P))})]})]})]})}const Ma={"poe1-elementalist-arc":`<?xml version="1.0" encoding="UTF-8"?>
<PathOfBuilding>
  <Build level="92" targetVersion="3_0" className="Witch" ascendClassName="Elementalist" ascendancyName="Elementalist" mainSocketGroup="1" activeWeaponSet="1" bandit="Alira" buildName="Elementalist Arc" />
  <Tree activeSpec="1">
    <Spec title="Default" treeVersion="3_30" classId="3" ascendClassId="0" nodes="54447,57264,37569,36542,4397,11420,4184,30225,58604,7938,14021,12379,44183,33296,36774,17579,1957,739,57226,59650,9650,25222,19374,6949,31875,60398,7388,47251,10490,22473,3452,40637,21678,32210,8948,27929,2292,33479,47312,55866,1346,11128,48362,18866,21934,60554,34661,44955,12852,1031,33779,34157,367,64401,55332,7555,55643,22062,13009,34098,39648,46340,60648,36634,45175,18359,45680,14211,60090,27659,38176,11659,38900,7503,32024,27203,7614,63976,45317,44723,16790,8135,27611,44983" />
  </Tree>
  <Skills activeSkillSet="1" defaultGemQuality="0">
    <SkillSet id="1" title="Default">
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Main 6L Arc" slot="Body Armour">
        <Gem gemId="poe1_arc" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_sup_spell_echo" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_sup_lightning_pen" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_sup_inspiration" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_sup_increased_crit_damage" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_sup_faster_casting" level="20" quality="20" enabled="true" />
      </Skill>
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Auras" slot="Helmet">
        <Gem gemId="poe1_wrath" level="20" quality="0" enabled="true" />
        <Gem gemId="poe1_discipline" level="20" quality="0" enabled="true" />
      </Skill>
    </SkillSet>
  </Skills>
  <Items activeItemSet="1">
    <Item id="1">
Rarity: RARE
Storm Whisper
Prophecy Wand
Quality: 20
Implicits: 1
38% increased Spell Damage
65% increased Spell Damage
18% increased Cast Speed
60% increased Critical Strike Chance for Spells
+48 to maximum Mana
+1 to Level of all Lightning Spell Skill Gems
    </Item>
    <Item id="2">
Rarity: RARE
Spirit Ward
Titanium Spirit Shield
Quality: 20
Implicits: 0
58% increased Spell Damage
+82 to maximum Life
+32% to Fire Resistance
+36% to Cold Resistance
    </Item>
    <Item id="3">
Rarity: RARE
Storm Crown
Hubris Circlet
Quality: 20
Implicits: 0
+95 to maximum Energy Shield
+75 to maximum Life
+40% to Lightning Resistance
+25% to Chaos Resistance
    </Item>
    <Item id="4">
Rarity: UNIQUE
Inpulsa&apos;s Broken Heart
Sadist Garb
Quality: 20
Implicits: 0
+105 to maximum Life
+45% to Lightning Resistance
40% increased Damage if you have Shocked an Enemy Recently
    </Item>
    <Item id="5">
Rarity: RARE
Gale Grip
Fingerless Silk Gloves
Quality: 20
Implicits: 0
+60 to maximum Life
+40% to Cold Resistance
20% increased Cast Speed
    </Item>
    <Item id="6">
Rarity: RARE
Storm Tread
Sorcerer Boots
Quality: 20
Implicits: 0
+80 to maximum Life
+38% to Fire Resistance
30% increased Movement Speed
    </Item>
    <Item id="7">
Rarity: RARE
Arc Pendant
Onyx Amulet
Quality: 20
Implicits: 1
+12 to all Attributes
+45 to maximum Life
+1 to Level of all Lightning Spell Skill Gems
+30% to Critical Strike Multiplier
    </Item>
    <Item id="8">
Rarity: RARE
Conduct Ring
Gold Ring
Quality: 20
Implicits: 1
+12% to Item Rarity
+70 to maximum Life
+42% to Lightning Resistance
+30 to maximum Mana
    </Item>
    <Item id="9">
Rarity: RARE
Volt Ring
Gold Ring
Quality: 20
Implicits: 1
+12% to Item Rarity
+65 to maximum Life
+45% to Cold Resistance
+35% to Fire Resistance
    </Item>
    <Item id="10">
Rarity: RARE
Storm Belt
Leather Belt
Quality: 20
Implicits: 1
+32 to maximum Life
+95 to maximum Life
+45% to Lightning Resistance
+20% to Chaos Resistance
    </Item>
    <Item id="11">
Rarity: MAGIC
Sulphur Flask
Quality: 20
Implicits: 0
40% increased Damage
    </Item>
    <Item id="12">
Rarity: MAGIC
Basalt Flask
Quality: 20
Implicits: 0
20% more Armour
    </Item>
    <Item id="13">
Rarity: MAGIC
Aquamarine Flask
Quality: 20
Implicits: 0
+30% to Cold Resistance
    </Item>
    <ItemSet id="1" title="Default">
      <Slot name="Weapon 1" itemId="1" />
      <Slot name="Weapon 2" itemId="2" />
      <Slot name="Helmet" itemId="3" />
      <Slot name="Body Armour" itemId="4" />
      <Slot name="Gloves" itemId="5" />
      <Slot name="Boots" itemId="6" />
      <Slot name="Amulet" itemId="7" />
      <Slot name="Ring 1" itemId="8" />
      <Slot name="Ring 2" itemId="9" />
      <Slot name="Belt" itemId="10" />
      <Slot name="Flask 1" itemId="11" active="true" />
      <Slot name="Flask 2" itemId="12" active="true" />
      <Slot name="Flask 3" itemId="13" active="true" />
    </ItemSet>
  </Items>
  <Config activeConfigSet="1">
    <ConfigSet id="1">
      <Input name="enemyLevel" number="84" />
      <Input name="enemyIsBoss" string="Guardian" />
      <Input name="enemyShocked" boolean="true" />
      <Input name="shockValue" number="20" />
    </ConfigSet>
  </Config>
  <Notes>Elementalist Arc endgame preset — Witch / Elementalist Lv.92, 6L Arc + Wrath + Discipline.</Notes>
</PathOfBuilding>`,"poe1-berserker-heavy-strike":`<?xml version="1.0" encoding="UTF-8"?>
<PathOfBuilding>
  <Build level="90" targetVersion="3_0" className="Marauder" ascendClassName="Berserker" ascendancyName="Berserker" mainSocketGroup="1" activeWeaponSet="1" bandit="None" buildName="Berserker Rage Heavy Strike" />
  <Tree activeSpec="1">
    <Spec title="Default" treeVersion="3_30" classId="1" ascendClassId="0" nodes="47175,31628,9511,23881,26523,58449,44606,50862,15405,33740,46910,65034,62021,15073,12702,50904,6981,36543,49412,31080,43374,64816,27140,27301,34959,6884,49178,30733,46578,29292,27718,12809,22627,55485,13714,15868,36047,2913,55913,45646,35192,55002,63048,44908,31931,15064,12536,30693,30691,476,24865,34031,56001,17201,19711,6580,11651,5408,29359,37887,33988,6446,20551,38777,40535,39768,19261,50422,3167,21650,33631,16775,34906,50288,8139,13782,19939,15438,24383,40653,50340,2355" />
  </Tree>
  <Skills activeSkillSet="1" defaultGemQuality="0">
    <SkillSet id="1" title="Default">
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Main Heavy Strike" slot="Weapon 1">
        <Gem gemId="poe1_heavystrike" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_supportrage" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_supportmeleephysicaldamage" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_sup_brutality" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_sup_faster_attacks" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_sup_impale" level="20" quality="20" enabled="true" />
      </Skill>
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Auras" slot="Helmet">
        <Gem gemId="poe1_hatred" level="20" quality="0" enabled="true" />
      </Skill>
    </SkillSet>
  </Skills>
  <Items activeItemSet="1">
    <Item id="1">
Rarity: RARE
Rage Cleaver
Vaal Axe
Quality: 20
Implicits: 1
25% chance to Maim on Hit
160% increased Physical Damage
Adds 35 to 70 Physical Damage
18% increased Attack Speed
+35% to Global Critical Strike Multiplier
    </Item>
    <Item id="2">
Rarity: RARE
Iron Wall
Titanium Spirit Shield
Quality: 20
Implicits: 0
+110 to maximum Life
+45% to Fire Resistance
+30% to Chaos Resistance
    </Item>
    <Item id="3">
Rarity: RARE
Rage Helm
Hubris Circlet
Quality: 20
Implicits: 0
+80 to maximum Life
+45% to Cold Resistance
40% increased Armour
    </Item>
    <Item id="4">
Rarity: RARE
Rage Plate
Glorious Plate
Quality: 20
Implicits: 0
+120 to maximum Life
+45% to Fire Resistance
+45% to Lightning Resistance
110% increased Armour
    </Item>
    <Item id="5">
Rarity: RARE
Rage Grip
Ancient Gauntlets
Quality: 20
Implicits: 0
+70 to maximum Life
+40% to Lightning Resistance
16% increased Attack Speed
    </Item>
    <Item id="6">
Rarity: RARE
Rage Stride
Ancient Greaves
Quality: 20
Implicits: 0
+80 to maximum Life
+38% to Cold Resistance
30% increased Movement Speed
    </Item>
    <Item id="7">
Rarity: RARE
Rage Pendant
Onyx Amulet
Quality: 20
Implicits: 1
+14 to all Attributes
+40 to maximum Life
+35% to Global Critical Strike Multiplier
+30 to Strength
    </Item>
    <Item id="8">
Rarity: RARE
Rage Ring
Gold Ring
Quality: 20
Implicits: 1
+12% to Item Rarity
+70 to maximum Life
+42% to Fire Resistance
+25 to Strength
    </Item>
    <Item id="9">
Rarity: RARE
Fury Ring
Gold Ring
Quality: 20
Implicits: 1
+12% to Item Rarity
+65 to maximum Life
+45% to Cold Resistance
+25 to Strength
    </Item>
    <Item id="10">
Rarity: RARE
Rage Belt
Leather Belt
Quality: 20
Implicits: 1
+34 to maximum Life
+100 to maximum Life
+45% to Lightning Resistance
+25 to Strength
    </Item>
    <Item id="11">
Rarity: MAGIC
Basalt Flask
Quality: 20
Implicits: 0
20% more Armour
    </Item>
    <Item id="12">
Rarity: MAGIC
Stibnite Flask
Quality: 20
Implicits: 0
20% more Evasion Rating
    </Item>
    <ItemSet id="1" title="Default">
      <Slot name="Weapon 1" itemId="1" />
      <Slot name="Weapon 2" itemId="2" />
      <Slot name="Helmet" itemId="3" />
      <Slot name="Body Armour" itemId="4" />
      <Slot name="Gloves" itemId="5" />
      <Slot name="Boots" itemId="6" />
      <Slot name="Amulet" itemId="7" />
      <Slot name="Ring 1" itemId="8" />
      <Slot name="Ring 2" itemId="9" />
      <Slot name="Belt" itemId="10" />
      <Slot name="Flask 1" itemId="11" active="true" />
      <Slot name="Flask 2" itemId="12" active="true" />
    </ItemSet>
  </Items>
  <Config activeConfigSet="1">
    <ConfigSet id="1">
      <Input name="enemyLevel" number="84" />
      <Input name="enemyIsBoss" string="Guardian" />
      <Input name="multiplierRage" number="30" />
    </ConfigSet>
  </Config>
  <Notes>Berserker 30 Rage Heavy Strike preset — Aspect of Carnage + Crave the Slaughter, Vaal Axe.</Notes>
</PathOfBuilding>`,"poe1-trickster-ice-spear":`<?xml version="1.0" encoding="UTF-8"?>
<PathOfBuilding>
  <Build level="90" targetVersion="3_0" className="Shadow" ascendClassName="Trickster" ascendancyName="Trickster" mainSocketGroup="1" activeWeaponSet="1" bandit="None" buildName="Trickster Escape Artist Ice Spear" />
  <Tree activeSpec="1">
    <Spec title="Default" treeVersion="3_30" classId="6" ascendClassId="0" nodes="44683,38129,11334,15549,20546,3656,33783,4502,20852,36585,42649,21301,37671,27659,8948,27929,32024,60554,11420,4184,44955,63639,64501,46136,58649,45272,8640,45838,4011,9355,49978,39861,24496,51786,20812,6534,61320,63799,55247,12189,5875,38176,11551,19635,44723,16790,53493,5823,9877,18865,48778,51923,46092,18033,33545,45456,11688,56153,14157,31371,35894,265,58244,27962,24050,42744,46896,62791,1822,49515,32710,6785,57746,31703,27415,127,51517,32210,11659,40637,55643,38900" />
  </Tree>
  <Skills activeSkillSet="1" defaultGemQuality="0">
    <SkillSet id="1" title="Default">
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Main Ice Spear" slot="Body Armour">
        <Gem gemId="poe1_icespear" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_sup_elemental_focus" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_supportcoldpenetration" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_supportaddedcolddamage" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_sup_faster_casting" level="20" quality="20" enabled="true" />
        <Gem gemId="poe1_sup_inspiration" level="20" quality="20" enabled="true" />
      </Skill>
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Auras" slot="Helmet">
        <Gem gemId="poe1_hatred" level="20" quality="0" enabled="true" />
      </Skill>
    </SkillSet>
  </Skills>
  <Items activeItemSet="1">
    <Item id="1">
Rarity: RARE
Frost Whisper
Prophecy Wand
Quality: 20
Implicits: 1
38% increased Spell Damage
70% increased Spell Damage
+1 to Level of all Cold Spell Skill Gems
20% increased Cast Speed
+40 to maximum Mana
    </Item>
    <Item id="2">
Rarity: RARE
Frost Ward
Titanium Spirit Shield
Quality: 20
Implicits: 0
60% increased Spell Damage
+85 to maximum Energy Shield
+35% to Cold Resistance
+30% to Lightning Resistance
    </Item>
    <Item id="3">
Rarity: RARE
Escape Crown
Hubris Circlet
Quality: 20
Implicits: 0
+140 to maximum Energy Shield
+70 to maximum Life
+42% to Cold Resistance
    </Item>
    <Item id="4">
Rarity: RARE
Escape Shroud
Assassin&apos;s Garb
Quality: 20
Implicits: 1
3% increased Movement Speed
+2000 to Evasion Rating
+120 to maximum Life
+45% to Lightning Resistance
+40% to Fire Resistance
    </Item>
    <Item id="5">
Rarity: RARE
Escape Grip
Fingerless Silk Gloves
Quality: 20
Implicits: 0
+70 to maximum Energy Shield
+60 to maximum Life
+38% to Fire Resistance
    </Item>
    <Item id="6">
Rarity: RARE
Escape Stride
Sorcerer Boots
Quality: 20
Implicits: 0
+90 to maximum Energy Shield
+75 to maximum Life
30% increased Movement Speed
    </Item>
    <Item id="7">
Rarity: RARE
Frost Pendant
Onyx Amulet
Quality: 20
Implicits: 1
+13 to all Attributes
+45 to maximum Life
+1 to Level of all Cold Spell Skill Gems
+30% to Critical Strike Multiplier
    </Item>
    <Item id="8">
Rarity: RARE
Frost Ring
Gold Ring
Quality: 20
Implicits: 1
+14% to Item Rarity
+70 to maximum Life
+44% to Cold Resistance
+35 to maximum Energy Shield
    </Item>
    <Item id="9">
Rarity: RARE
Shade Ring
Gold Ring
Quality: 20
Implicits: 1
+14% to Item Rarity
+65 to maximum Life
+45% to Lightning Resistance
+35 to maximum Energy Shield
    </Item>
    <Item id="10">
Rarity: RARE
Escape Belt
Leather Belt
Quality: 20
Implicits: 1
+32 to maximum Life
+95 to maximum Life
+45% to Cold Resistance
+25% to Chaos Resistance
    </Item>
    <Item id="11">
Rarity: MAGIC
Aquamarine Flask
Quality: 20
Implicits: 0
+30% to Cold Resistance
    </Item>
    <Item id="12">
Rarity: MAGIC
Basalt Flask
Quality: 20
Implicits: 0
20% more Armour
    </Item>
    <ItemSet id="1" title="Default">
      <Slot name="Weapon 1" itemId="1" />
      <Slot name="Weapon 2" itemId="2" />
      <Slot name="Helmet" itemId="3" />
      <Slot name="Body Armour" itemId="4" />
      <Slot name="Gloves" itemId="5" />
      <Slot name="Boots" itemId="6" />
      <Slot name="Amulet" itemId="7" />
      <Slot name="Ring 1" itemId="8" />
      <Slot name="Ring 2" itemId="9" />
      <Slot name="Belt" itemId="10" />
      <Slot name="Flask 1" itemId="11" active="true" />
      <Slot name="Flask 2" itemId="12" active="true" />
    </ItemSet>
  </Items>
  <Config activeConfigSet="1">
    <ConfigSet id="1">
      <Input name="enemyLevel" number="84" />
      <Input name="enemyIsBoss" string="Guardian" />
      <Input name="enemyChilled" boolean="true" />
    </ConfigSet>
  </Config>
  <Notes>Trickster Escape Artist Ice Spear preset — high Evasion body + high ES helmet hybrid defence.</Notes>
</PathOfBuilding>`,"poe2-duelist-master-at-arms":`<?xml version="1.0" encoding="UTF-8"?>
<PathOfBuilding2>
  <Build level="90" targetVersion="0_1" className="Duelist" ascendClassName="Master at Arms" ascendancyName="Master at Arms" mainSocketGroup="1" activeWeaponSet="1" bandit="None" buildName="Master at Arms Cyclone" />
  <Tree activeSpec="1">
    <Spec title="Default" treeVersion="1_0" classId="3" ascendClassId="1" classInternalId="3" ascendancyInternalId="Duelist1" nodes="50986,56910,34061,52442,97,59915,44836,38779,44605,59881,42500,7741,38888,9941,28556,50609,14926,43383,43201,29328,7721,54232,16168,25374,45969,28510,61438,42350,59779,48006,55478,53853,36170,49280,28693,41512,43575,17686,58109,49657,54417,35743,14394,59281,62237,1221,11826,17726,33053,10909,16489,35855,37190,26520,7628,28370,10247,56616,13562,23650,17340,62051,21755,48635,63526,58939,30990,26319,14340,62386,50042,34463,2349,635,42459" weaponSet1Nodes="" weaponSet2Nodes="" />
  </Tree>
  <Skills activeSkillSet="1" defaultGemQuality="0">
    <SkillSet id="1" title="Default">
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Main Cyclone" slot="Weapon 1" weaponSets="1,2">
        <Gem gemId="poe2_cyclone" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_rapidattackssupport" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_closecombatsupport" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_brutalitysupport" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_executesupport" level="20" quality="20" enabled="true" />
      </Skill>
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Spirit Buffs" weaponSets="1,2">
        <Gem gemId="poe2_heraldofash" level="20" quality="0" enabled="true" />
        <Gem gemId="poe2_winddancer" level="20" quality="0" enabled="true" />
      </Skill>
    </SkillSet>
  </Skills>
  <Items activeItemSet="1">
    <Item id="1">
Rarity: RARE
Daresso&apos;s Edge
Ancestral Sword
Quality: 20
Implicits: 0
165% increased Physical Damage
Adds 38 to 72 Physical Damage
22% increased Attack Speed
+35% to Global Critical Strike Multiplier
    </Item>
    <Item id="2">
Rarity: RARE
Arena Helm
Noble Circlet
Quality: 20
Implicits: 0
+110 to maximum Life
+42% to Fire Resistance
+38% to Cold Resistance
+280 to Armour
    </Item>
    <Item id="3">
Rarity: RARE
Gladiator Mail
Feathered Raiment
Quality: 20
Implicits: 0
+150 to maximum Life
+45% to Lightning Resistance
+42% to Fire Resistance
+650 to Armour
    </Item>
    <Item id="4">
Rarity: RARE
Duelist Grips
Adorned Gloves
Quality: 20
Implicits: 0
+85 to maximum Life
18% increased Attack Speed
+38% to Cold Resistance
Adds 12 to 24 Physical Damage to Attacks
    </Item>
    <Item id="5">
Rarity: RARE
Arena Greaves
Bladed Shoes
Quality: 20
Implicits: 0
+90 to maximum Life
30% increased Movement Speed
+40% to Lightning Resistance
    </Item>
    <Item id="6">
Rarity: RARE
Blade Talisman
Amber Amulet
Quality: 20
Implicits: 0
+70 to maximum Life
+2 to Level of all Melee Skills
+35 to Spirit
+30 to Strength
    </Item>
    <Item id="7">
Rarity: RARE
Crimson Band
Amethyst Ring
Quality: 20
Implicits: 0
+75 to maximum Life
Adds 10 to 20 Physical Damage to Attacks
+40% to Fire Resistance
+25% to Chaos Resistance
    </Item>
    <Item id="8">
Rarity: RARE
Steel Loop
Emerald Ring
Quality: 20
Implicits: 0
+70 to maximum Life
+42% to Cold Resistance
+35% to Lightning Resistance
+30 to Dexterity
    </Item>
    <Item id="9">
Rarity: RARE
Warlord Sash
Heavy Belt
Quality: 20
Implicits: 0
+110 to maximum Life
+40% to Fire Resistance
+35 to Strength
    </Item>
    <ItemSet id="1" title="Default">
      <Slot name="Weapon 1" itemId="1" />
      <Slot name="Helmet" itemId="2" />
      <Slot name="Body Armour" itemId="3" />
      <Slot name="Gloves" itemId="4" />
      <Slot name="Boots" itemId="5" />
      <Slot name="Amulet" itemId="6" />
      <Slot name="Ring 1" itemId="7" />
      <Slot name="Ring 2" itemId="8" />
      <Slot name="Belt" itemId="9" />
    </ItemSet>
  </Items>
  <Config activeConfigSet="1">
    <ConfigSet id="1">
      <Input name="enemyLevel" number="84" />
      <Input name="enemyIsBoss" string="Guardian" />
    </ConfigSet>
  </Config>
  <Notes>PoE 2 1.0 Duelist / Master at Arms Cyclone preset — Ancestral Sword, Manifold Master + Deadly Current.</Notes>
</PathOfBuilding2>`,"poe2-shadow-assassin-dagger":`<?xml version="1.0" encoding="UTF-8"?>
<PathOfBuilding2>
  <Build level="90" targetVersion="0_1" className="Shadow" ascendClassName="Assassin" ascendancyName="Assassin" mainSocketGroup="1" activeWeaponSet="1" bandit="None" buildName="Assassin Shadow Assault" />
  <Tree activeSpec="1">
    <Spec title="Default" treeVersion="1_0" classId="4" ascendClassId="1" classInternalId="4" ascendancyInternalId="Shadow1" nodes="44683,34168,4157,49220,53960,17248,55342,10364,62984,21336,63064,65437,48198,29361,17366,18970,52980,2254,60685,42736,4203,30555,53941,62841,56045,61196,8975,17548,630,13419,28992,16460,24825,29479,34136,13411,55276,44343,27176,64643,56360,58329,9642,14666,17973,4748,32664,32681,27671,5188,36931,64056,27910,38676,20916,53698,46782,21746,43691,24647,5702,56493,51522,43877,32701,50469,5162,1053,43404,12799,49159" weaponSet1Nodes="" weaponSet2Nodes="" />
  </Tree>
  <Skills activeSkillSet="1" defaultGemQuality="0">
    <SkillSet id="1" title="Default">
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Main Shadow Assault" slot="Weapon 1" weaponSets="1,2">
        <Gem gemId="poe2_shadowassault" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_rapidattackssupport" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_sup_supercritical" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_ambushsupport" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_closecombatsupport" level="20" quality="20" enabled="true" />
      </Skill>
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Spirit Buffs" weaponSets="1,2">
        <Gem gemId="poe2_ghostdance" level="20" quality="0" enabled="true" />
        <Gem gemId="poe2_winddancer" level="20" quality="0" enabled="true" />
      </Skill>
    </SkillSet>
  </Skills>
  <Items activeItemSet="1">
    <Item id="1">
Rarity: RARE
Nightfang Dirk
Arcane Dirk
Quality: 20
Implicits: 0
155% increased Physical Damage
Adds 24 to 48 Physical Damage
20% increased Attack Speed
+35% to Global Critical Strike Multiplier
    </Item>
    <Item id="2">
Rarity: RARE
Phantom Hood
Druidic Circlet
Quality: 20
Implicits: 0
+110 to maximum Energy Shield
+85 to maximum Life
+42% to Lightning Resistance
    </Item>
    <Item id="3">
Rarity: RARE
Nightveil Jacket
Sacramental Robe
Quality: 20
Implicits: 0
+210 to maximum Energy Shield
+110 to maximum Life
+45% to Cold Resistance
+42% to Fire Resistance
    </Item>
    <Item id="4">
Rarity: RARE
Shade Gloves
Grim Gloves
Quality: 20
Implicits: 0
+85 to maximum Energy Shield
+75 to maximum Life
18% increased Attack Speed
+35% to Fire Resistance
    </Item>
    <Item id="5">
Rarity: RARE
Silent Boots
Quickslip Shoes
Quality: 20
Implicits: 0
+85 to maximum Energy Shield
+80 to maximum Life
30% increased Movement Speed
+38% to Cold Resistance
    </Item>
    <Item id="6">
Rarity: RARE
Shadow Pendant
Amber Amulet
Quality: 20
Implicits: 0
+65 to maximum Life
+35% to Global Critical Strike Multiplier
+30 to Spirit
+30 to Dexterity
    </Item>
    <Item id="7">
Rarity: RARE
Dusk Band
Amethyst Ring
Quality: 20
Implicits: 0
+70 to maximum Life
+42% to Lightning Resistance
+25% to Chaos Resistance
Adds 10 to 20 Physical Damage to Attacks
    </Item>
    <Item id="8">
Rarity: RARE
Eclipse Ring
Emerald Ring
Quality: 20
Implicits: 0
+70 to maximum Life
+42% to Cold Resistance
+35% to Fire Resistance
+30 to Dexterity
    </Item>
    <Item id="9">
Rarity: RARE
Assassin Sash
Fine Belt
Quality: 20
Implicits: 0
+100 to maximum Life
+42% to Lightning Resistance
+25% to Chaos Resistance
    </Item>
    <ItemSet id="1" title="Default">
      <Slot name="Weapon 1" itemId="1" />
      <Slot name="Helmet" itemId="2" />
      <Slot name="Body Armour" itemId="3" />
      <Slot name="Gloves" itemId="4" />
      <Slot name="Boots" itemId="5" />
      <Slot name="Amulet" itemId="6" />
      <Slot name="Ring 1" itemId="7" />
      <Slot name="Ring 2" itemId="8" />
      <Slot name="Belt" itemId="9" />
    </ItemSet>
  </Items>
  <Config activeConfigSet="1">
    <ConfigSet id="1">
      <Input name="enemyLevel" number="84" />
      <Input name="enemyIsBoss" string="Guardian" />
    </ConfigSet>
  </Config>
  <Notes>PoE 2 1.0 Shadow / Assassin Shadow Assault preset — Arcane Dirk, Prospero's Blade + Reaper's Touch.</Notes>
</PathOfBuilding2>`,"poe2-stormweaver-spark":`<?xml version="1.0" encoding="UTF-8"?>
<PathOfBuilding2>
  <Build level="90" targetVersion="0_1" className="Sorceress" ascendClassName="Stormweaver" ascendancyName="Stormweaver" mainSocketGroup="1" activeWeaponSet="1" bandit="None" buildName="Stormweaver Archmage Spark" />
  <Tree activeSpec="1">
    <Spec title="Default" treeVersion="1_0" classId="7" ascendClassId="1" classInternalId="7" ascendancyInternalId="Sorceress1" nodes="54447,44871,56216,9485,60685,1826,39037,57710,8616,46819,42736,4203,30555,53960,8975,61196,56045,24647,43691,21746,32701,29517,65009,60505,28050,21280,30047,18882,26786,64352,4739,18845,1755,41965,30346,34006,15408,29695,43736,2254,22419,18407,47555,53697,3041,59795,10156,28950,12777,32597,49046,8569,46034,41029,25557,55668,29240,31977,10159,3567,19240,46358,30979,44733,1433,15782,53675,59498,54814,6744,49357,32194,28002,49938,51184,29502,47307,40721,2857,49759,8867,64789" weaponSet1Nodes="" weaponSet2Nodes="" />
  </Tree>
  <Skills activeSkillSet="1" defaultGemQuality="0">
    <SkillSet id="1" title="Default">
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Main Spark" slot="Weapon 1" weaponSets="1,2">
        <Gem gemId="poe2_spark" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_sup_considered_casting" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_arcanesurgesupport" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_sup_supercritical" level="20" quality="20" enabled="true" />
      </Skill>
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Spirit Buffs" weaponSets="1,2">
        <Gem gemId="poe2_archmage" level="20" quality="0" enabled="true" />
      </Skill>
    </SkillSet>
  </Skills>
  <Items activeItemSet="1">
    <Item id="1">
Rarity: RARE
Voltaic Focus
Attuned Wand
Quality: 20
Implicits: 1
Grants Skill: Level 20 Mana Drain
+4 to Level of all Lightning Spell Skills
100% increased Spell Damage
25% increased Cast Speed
+120 to maximum Mana
    </Item>
    <Item id="2">
Rarity: RARE
Storm Crown
Noble Circlet
Quality: 20
Implicits: 0
+120 to maximum Energy Shield
+80 to maximum Life
+40% to Lightning Resistance
    </Item>
    <Item id="3">
Rarity: RARE
Archmage Robe
Feathered Raiment
Quality: 20
Implicits: 0
+220 to maximum Energy Shield
+100 to maximum Life
+45% to Cold Resistance
+40% to Fire Resistance
    </Item>
    <Item id="4">
Rarity: RARE
Spark Gloves
Adorned Gloves
Quality: 20
Implicits: 0
+90 to maximum Energy Shield
+60 to maximum Life
+38% to Lightning Resistance
    </Item>
    <Item id="5">
Rarity: RARE
Spark Shoes
Bladed Shoes
Quality: 20
Implicits: 0
+90 to maximum Energy Shield
+70 to maximum Life
30% increased Movement Speed
    </Item>
    <Item id="6">
Rarity: RARE
Mana Amulet
Amber Amulet
Quality: 20
Implicits: 0
+60 to maximum Mana
+45 to maximum Life
+30% to Lightning Resistance
+20 to Spirit
    </Item>
    <Item id="7">
Rarity: RARE
Spark Ring
Amethyst Ring
Quality: 20
Implicits: 0
+70 to maximum Life
+42% to Lightning Resistance
+40 to maximum Mana
    </Item>
    <Item id="8">
Rarity: RARE
Storm Ring
Emerald Ring
Quality: 20
Implicits: 0
+65 to maximum Life
+45% to Cold Resistance
+35 to maximum Mana
    </Item>
    <Item id="9">
Rarity: RARE
Mana Belt
Fine Belt
Quality: 20
Implicits: 0
+100 to maximum Life
+45% to Fire Resistance
+50 to maximum Mana
    </Item>
    <ItemSet id="1" title="Default">
      <Slot name="Weapon 1" itemId="1" />
      <Slot name="Helmet" itemId="2" />
      <Slot name="Body Armour" itemId="3" />
      <Slot name="Gloves" itemId="4" />
      <Slot name="Boots" itemId="5" />
      <Slot name="Amulet" itemId="6" />
      <Slot name="Ring 1" itemId="7" />
      <Slot name="Ring 2" itemId="8" />
      <Slot name="Belt" itemId="9" />
    </ItemSet>
  </Items>
  <Config activeConfigSet="1">
    <ConfigSet id="1">
      <Input name="enemyLevel" number="84" />
      <Input name="enemyIsBoss" string="Guardian" />
      <Input name="enemyShocked" boolean="true" />
      <Input name="shockValue" number="30" />
    </ConfigSet>
  </Config>
  <Notes>PoE 2 1.0 Stormweaver Archmage Spark preset — +4 Lightning Wand, Strike Twice + Constant Gale.</Notes>
</PathOfBuilding2>`,"poe2-ranger-lightning-arrow":`<?xml version="1.0" encoding="UTF-8"?>
<PathOfBuilding2>
  <Build level="90" targetVersion="0_1" className="Ranger" ascendClassName="Deadeye" ascendancyName="Deadeye" mainSocketGroup="1" activeWeaponSet="1" bandit="None" buildName="Ranger Lightning Arrow" />
  <Tree activeSpec="1">
    <Spec title="Default" treeVersion="1_0" classId="2" ascendClassId="1" classInternalId="2" ascendancyInternalId="Ranger1" nodes="50459,56651,35234,6789,4313,35660,18548,28992,13828,49691,31409,50437,1140,15507,48401,35987,38143,43746,16460,24825,29479,34136,13411,48198,29361,17366,10909,16489,48568,26786,42250,16484,5702,24647,56045,61196,12925,36479,64352,44345,48833,15975,62984,21336,49220,33866,7576,13783,22795,43923,50328,61106,61312,29582,29843,19470,55397,59653,6772,60738,50469,44239,55227,24239,55276,26931,39964,65437,40068,18970,46990,30,3987,5817,39723" weaponSet1Nodes="" weaponSet2Nodes="" />
  </Tree>
  <Skills activeSkillSet="1" defaultGemQuality="0">
    <SkillSet id="1" title="Default">
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Main Lightning Arrow" slot="Weapon 1" weaponSets="1,2">
        <Gem gemId="poe2_lightning_arrow" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_elementalfocussupport" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_rapidattackssupport" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_starbornonslaught" level="20" quality="20" enabled="true" />
      </Skill>
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Herald" weaponSets="1,2">
        <Gem gemId="poe2_herald_of_thunder" level="20" quality="0" enabled="true" />
      </Skill>
    </SkillSet>
  </Skills>
  <Items activeItemSet="1">
    <Item id="1">
Rarity: RARE
Stormstring
Dualstring Bow
Quality: 20
Implicits: 1
+50% Surpassing chance to fire an additional Arrow
+3 to Level of all Lightning Skills
150% increased Physical Damage
Adds 45 to 90 Lightning Damage
20% increased Attack Speed
    </Item>
    <Item id="2">
Rarity: RARE
Ranger Hood
Desert Circlet
Quality: 20
Implicits: 0
+100 to maximum Life
+45% to Lightning Resistance
40% increased Evasion Rating
    </Item>
    <Item id="3">
Rarity: RARE
Ranger Coat
Vile Robe
Quality: 20
Implicits: 0
+180 to maximum Energy Shield
+110 to maximum Life
+45% to Cold Resistance
+40% to Fire Resistance
    </Item>
    <Item id="4">
Rarity: RARE
Swift Gloves
Baroque Gloves
Quality: 20
Implicits: 0
+80 to maximum Life
+40% to Lightning Resistance
16% increased Attack Speed
    </Item>
    <Item id="5">
Rarity: RARE
Swift Boots
Charmed Shoes
Quality: 20
Implicits: 0
+85 to maximum Life
+38% to Cold Resistance
30% increased Movement Speed
    </Item>
    <Item id="6">
Rarity: RARE
Arrow Amulet
Amber Amulet
Quality: 20
Implicits: 0
+50 to maximum Life
+35% to Global Critical Strike Multiplier
+30 to Dexterity
    </Item>
    <Item id="7">
Rarity: RARE
Arrow Ring
Emerald Ring
Quality: 20
Implicits: 0
+70 to maximum Life
+42% to Lightning Resistance
+30 to Dexterity
    </Item>
    <Item id="8">
Rarity: RARE
Gale Ring
Amethyst Ring
Quality: 20
Implicits: 0
+65 to maximum Life
+45% to Cold Resistance
+25% to Chaos Resistance
    </Item>
    <Item id="9">
Rarity: RARE
Fletch Belt
Heavy Belt
Quality: 20
Implicits: 0
+100 to maximum Life
+45% to Fire Resistance
+30 to Strength
    </Item>
    <ItemSet id="1" title="Default">
      <Slot name="Weapon 1" itemId="1" />
      <Slot name="Helmet" itemId="2" />
      <Slot name="Body Armour" itemId="3" />
      <Slot name="Gloves" itemId="4" />
      <Slot name="Boots" itemId="5" />
      <Slot name="Amulet" itemId="6" />
      <Slot name="Ring 1" itemId="7" />
      <Slot name="Ring 2" itemId="8" />
      <Slot name="Belt" itemId="9" />
    </ItemSet>
  </Items>
  <Config activeConfigSet="1">
    <ConfigSet id="1">
      <Input name="enemyLevel" number="84" />
      <Input name="enemyIsBoss" string="Guardian" />
      <Input name="buffOnslaught" boolean="true" />
    </ConfigSet>
  </Config>
  <Notes>PoE 2 1.0 Ranger / Deadeye Lightning Arrow preset — +3 Bow, Gathering Winds + Mirage Deadeye.</Notes>
</PathOfBuilding2>`,"poe2-monk-tempest-flurry":`<?xml version="1.0" encoding="UTF-8"?>
<PathOfBuilding2>
  <Build level="90" targetVersion="0_1" className="Monk" ascendClassName="Invoker" ascendancyName="Invoker" mainSocketGroup="1" activeWeaponSet="1" bandit="None" buildName="Invoker Tempest Flurry" />
  <Tree activeSpec="1">
    <Spec title="Default" treeVersion="1_0" classId="10" ascendClassId="2" classInternalId="10" ascendancyInternalId="Monk2" nodes="44683,10364,55342,17248,53960,49220,52980,44343,55276,13411,34136,29479,50469,32701,26598,54176,55463,27875,30555,4203,49046,8569,47177,11672,40783,15358,10320,14548,3443,55180,42736,60685,1826,39037,57710,4456,34058,59376,46358,30979,44733,10742,8357,18970,17366,29361,48198,15975,59541,2254,13769,59636,3242,51184,22314,22821,56935,60230,10192,3823,42857,7576,33866,8975,4157,14725,44223,21336,36778,58182,5702,24239,24825,44239,9994,7621,17268,8143,23415" weaponSet1Nodes="" weaponSet2Nodes="" />
  </Tree>
  <Skills activeSkillSet="1" defaultGemQuality="0">
    <SkillSet id="1" title="Default">
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Main Tempest Flurry" slot="Weapon 1" weaponSets="1,2">
        <Gem gemId="poe2_tempestflurry" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_rapidattackssupport" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_sup_supercritical" level="20" quality="20" enabled="true" />
        <Gem gemId="poe2_starbornonslaught" level="20" quality="20" enabled="true" />
      </Skill>
      <Skill enabled="true" mainActiveSkill="1" mainActiveSkillCalcs="1" label="Spirit Buffs" weaponSets="1,2">
        <Gem gemId="poe2_grim_feast" level="20" quality="0" enabled="true" />
      </Skill>
    </SkillSet>
  </Skills>
  <Items activeItemSet="1">
    <Item id="1">
Rarity: RARE
Stormstaff
Crackling Quarterstaff
Quality: 20
Implicits: 0
Adds 60 to 120 Lightning Damage
180% increased Physical Damage
25% increased Attack Speed
+35% to Global Critical Strike Multiplier
    </Item>
    <Item id="2">
Rarity: RARE
Monk Hood
Druidic Circlet
Quality: 20
Implicits: 0
+100 to maximum Energy Shield
+85 to maximum Life
+42% to Lightning Resistance
    </Item>
    <Item id="3">
Rarity: RARE
Monk Robe
Sacramental Robe
Quality: 20
Implicits: 0
+200 to maximum Energy Shield
+110 to maximum Life
+45% to Cold Resistance
+40% to Fire Resistance
    </Item>
    <Item id="4">
Rarity: RARE
Monk Gloves
Grim Gloves
Quality: 20
Implicits: 0
+90 to maximum Energy Shield
+70 to maximum Life
18% increased Attack Speed
    </Item>
    <Item id="5">
Rarity: RARE
Monk Boots
Quickslip Shoes
Quality: 20
Implicits: 0
+90 to maximum Energy Shield
+80 to maximum Life
30% increased Movement Speed
    </Item>
    <Item id="6">
Rarity: RARE
Monk Amulet
Amber Amulet
Quality: 20
Implicits: 0
+55 to maximum Life
+35% to Global Critical Strike Multiplier
+30 to Dexterity
    </Item>
    <Item id="7">
Rarity: RARE
Monk Ring
Amethyst Ring
Quality: 20
Implicits: 0
+70 to maximum Life
+42% to Lightning Resistance
+30 to maximum Energy Shield
    </Item>
    <Item id="8">
Rarity: RARE
Storm Ring
Emerald Ring
Quality: 20
Implicits: 0
+65 to maximum Life
+45% to Cold Resistance
+30 to maximum Energy Shield
    </Item>
    <Item id="9">
Rarity: RARE
Monk Belt
Fine Belt
Quality: 20
Implicits: 0
+100 to maximum Life
+45% to Fire Resistance
+25% to Chaos Resistance
    </Item>
    <ItemSet id="1" title="Default">
      <Slot name="Weapon 1" itemId="1" />
      <Slot name="Helmet" itemId="2" />
      <Slot name="Body Armour" itemId="3" />
      <Slot name="Gloves" itemId="4" />
      <Slot name="Boots" itemId="5" />
      <Slot name="Amulet" itemId="6" />
      <Slot name="Ring 1" itemId="7" />
      <Slot name="Ring 2" itemId="8" />
      <Slot name="Belt" itemId="9" />
    </ItemSet>
  </Items>
  <Config activeConfigSet="1">
    <ConfigSet id="1">
      <Input name="enemyLevel" number="84" />
      <Input name="enemyIsBoss" string="Guardian" />
      <Input name="buffOnslaught" boolean="true" />
    </ConfigSet>
  </Config>
  <Notes>PoE 2 1.0 Monk / Invoker Tempest Flurry preset — Crackling Quarterstaff, I am the Thunder + Lead me through Grace.</Notes>
</PathOfBuilding2>`},Ke=[{id:"poe2-duelist-master-at-arms",game:"poe2",versionLabel:"PoE 2 · 1.0",titleZh:"武器大师 · 旋风斩巨剑",titleZhTw:"武器大師 · 旋風斬巨劍",titleEn:"Master at Arms Cyclone",roleZh:"决斗者 / 武器大师 · Lv.90",roleZhTw:"決鬥者 / 武器大師 · Lv.90",roleEn:"Duelist / Master at Arms · Lv.90",tagsZh:["1.0 新职业","旋风斩","先祖之剑","多面大师"],tagsZhTw:["1.0 新職業","旋風斬","先祖之劍","百藝大師"],tagsEn:["1.0 New Class","Cyclone","Ancestral Sword","Manifold Master"]},{id:"poe2-shadow-assassin-dagger",game:"poe2",versionLabel:"PoE 2 · 1.0",titleZh:"刺客 · 暗影突袭暴击匕首",titleZhTw:"刺客 · 潛影突襲暴擊匕首",titleEn:"Assassin Shadow Assault",roleZh:"暗影 / 刺客 · Lv.90",roleZhTw:"暗影 / 刺客 · Lv.90",roleEn:"Shadow / Assassin · Lv.90",tagsZh:["1.0 新职业","暗影突袭","秘术短匕","死神之触"],tagsZhTw:["1.0 新職業","潛影突襲","秘術短匕","死神之觸"],tagsEn:["1.0 New Class","Shadow Assault","Arcane Dirk","Reaper's Touch"]},{id:"poe2-stormweaver-spark",game:"poe2",versionLabel:"PoE 2 · 1.0",titleZh:"风暴编织者 · 大法师电球",titleZhTw:"風暴編織者 · 大法師電球",titleEn:"Stormweaver Archmage Spark",roleZh:"魔巫 / 风暴编织者 · Lv.90",roleZhTw:"魔巫 / 風暴編織者 · Lv.90",roleEn:"Sorceress / Stormweaver · Lv.90",tagsZh:["电球","大法师","+4 闪电法杖","惊霆复至"],tagsZhTw:["電球","大法師","+4 閃電法杖","驚霆復至"],tagsEn:["Spark","Archmage","+4 Lightning Wand","Strike Twice"]},{id:"poe2-ranger-lightning-arrow",game:"poe2",versionLabel:"PoE 2 · 1.0",titleZh:"游侠 · 闪电箭矢 +3 弓",titleZhTw:"遊俠 · 閃電箭矢 +3 弓",titleEn:"Ranger Lightning Arrow",roleZh:"游侠 / 锐眼 · Lv.90",roleZhTw:"遊俠 / 銳眼 · Lv.90",roleEn:"Ranger / Deadeye · Lv.90",tagsZh:["闪电箭矢","+3 弓","快速攻击 I","聚风"],tagsZhTw:["閃電箭矢","+3 弓","疾速攻擊 I","聚風"],tagsEn:["Lightning Arrow","+3 Bow","Rapid Attacks I","Gathering Winds"]},{id:"poe2-monk-tempest-flurry",game:"poe2",versionLabel:"PoE 2 · 1.0",titleZh:"行者 · 风暴乱舞霹雳节杖",titleZhTw:"武僧 · 暴風亂舞霹靂節杖",titleEn:"Invoker Tempest Flurry",roleZh:"行者 / 祈求者 · Lv.90",roleZhTw:"武僧 / 祈求者 · Lv.90",roleEn:"Monk / Invoker · Lv.90",tagsZh:["风暴乱舞","霹雳节杖","我即雷霆","精魂保留"],tagsZhTw:["暴風亂舞","霹靂節杖","我即雷霆","精魂保留"],tagsEn:["Tempest Flurry","Crackling Quarterstaff","I am the Thunder","Spirit reserve"]},{id:"poe1-elementalist-arc",game:"poe1",versionLabel:"PoE 1 · 3.30",titleZh:"元素使 · 电弧开荒",titleZhTw:"元素使 · 電弧開荒",titleEn:"Elementalist Arc",roleZh:"女巫 / 元素使 · Lv.92",roleZhTw:"女巫 / 元素使 · Lv.92",roleEn:"Witch / Elementalist · Lv.92",tagsZh:["6L 电弧","雷霆 + 纪律","元素使升华","开荒友好"],tagsZhTw:["6L 電弧","雷霆 + 紀律","元素使昇華","開荒友善"],tagsEn:["6L Arc","Wrath + Discipline","Elementalist","League starter"]},{id:"poe1-berserker-heavy-strike",game:"poe1",versionLabel:"PoE 1 · 3.30",titleZh:"暴徒 · 30 怒火重击",titleZhTw:"暴徒 · 30 怒火重擊",titleEn:"Berserker Rage Heavy Strike",roleZh:"野蛮人 / 暴徒 · Lv.90",roleZhTw:"野蠻人 / 暴徒 · Lv.90",roleEn:"Marauder / Berserker · Lv.90",tagsZh:["30 怒火","瓦尔巨斧","血肉盛宴","狂怒屠杀"],tagsZhTw:["30 怒火","瓦爾巨斧","血肉盛宴","狂怒屠殺"],tagsEn:["30 Rage","Vaal Axe","Aspect of Carnage","Crave the Slaughter"]},{id:"poe1-trickster-ice-spear",game:"poe1",versionLabel:"PoE 1 · 3.30",titleZh:"欺诈师 · 逃脱大师冰矛",titleZhTw:"詐欺師 · 逃脫大師冰矛",titleEn:"Trickster Escape Artist Ice Spear",roleZh:"暗影刺客 / 欺诈师 · Lv.90",roleZhTw:"暗影刺客 / 詐欺師 · Lv.90",roleEn:"Shadow / Trickster · Lv.90",tagsZh:["逃脱大师","高闪避胸甲","高护盾头盔","冰矛"],tagsZhTw:["逃脫大師","高閃避胸甲","高護盾頭盔","冰矛"],tagsEn:["Escape Artist","High Evasion Body","High ES Helmet","Ice Spear"]}],Qa={amber:"border-amber-500/35 bg-amber-500/10 text-amber-200",emerald:"border-emerald-500/35 bg-emerald-500/10 text-emerald-200",sky:"border-sky-500/35 bg-sky-500/10 text-sky-200"};let kt=0;const Oe=ca();function ii(){const{locale:t,build:s,importFocusNonce:l,savedBuildCount:n,openBuildLibraryModal:h,corsProxyUrl:d,setCorsProxyUrl:y,replaceBuild:m,updatePoe2PlannerMeta:k,setPoe2PlannerSlotNote:I,loadSampleBuild:R,ensureOfficialDataLoaded:p,ensureBuildCodecDataLoaded:c,ensureSecondaryDataLoaded:x,ensureLocaleOverlayLoaded:u}=ye(),[g,B]=r.useState(""),[W,ie]=r.useState(()=>oa(d)),me=r.useMemo(()=>{const{kind:i,detail:S}=ma(g);return da(i,t,S)},[g,t]),D=r.useRef(null),w=r.useRef(!0),b=r.useRef(null),[M,Z]=r.useState(!1),[re,_]=r.useState(!1),[Q,z]=r.useState(!1),[G,$]=r.useState(null),[se,ke]=r.useState(null),[ue,X]=r.useState(!1),[T,de]=r.useState("all"),[K,U]=r.useState(null),[je,ce]=r.useState(null),[Be,Fe]=r.useState(!1),[Le,qe]=r.useState(!1),[F,ve]=r.useState("pc"),[ne,$e]=r.useState(""),[Y,Ge]=r.useState(""),[he,Re]=r.useState(""),[o,P]=r.useState(""),[q,we]=r.useState(""),[Te,Ne]=r.useState(!1),[ee,J]=r.useState(null),[le,xe]=r.useState([]),[L,Pe]=r.useState(!1),[jt,at]=r.useState(!1),te=ue||L||je!==null||jt,V=s.game==="poe2",it=wt(t),We=r.useMemo(()=>V||!ne.trim()||!Y.trim()?null:Mt({realm:F,accountName:ne,characterName:Y}),[V,F,ne,Y]),Ze=r.useCallback(()=>{var S;const i=D.current;i==null||i.focus({preventScroll:!0}),i==null||i.scrollIntoView({behavior:(S=window.matchMedia)!=null&&S.call(window,"(prefers-reduced-motion: reduce)").matches?"instant":"smooth",block:"center"})},[]);r.useEffect(()=>(w.current=!0,()=>{w.current=!1,Oe.invalidateIfActive(b.current),b.current=null}),[]),r.useEffect(()=>{l>0&&l!==kt&&(kt=l,Ze())},[l,Ze]);const ge=r.useMemo(()=>Qt(s),[s]),Je=r.useMemo(()=>typeof window>"u"?`#pob=${ge}`:`${window.location.origin}${window.location.pathname}#pob=${ge}`,[ge]),pe=r.useMemo(()=>Ft(s),[s]),st=r.useMemo(()=>pe.split(`
`).length,[pe]),nt=r.useMemo(()=>new TextEncoder().encode(pe).length,[pe]),rt=r.useMemo(()=>T==="all"?Ke:Ke.filter(i=>i.game===T),[T]),Ee=()=>{Oe.invalidateIfActive(b.current),b.current=null,X(!1)},lt=async i=>{Ee(),ce(`sample-${i}`);try{await R(i)}finally{w.current&&ce(null)}},Bt=async i=>{Ee();const S=Ma[i.id];if(!S)return;ce(i.id),U(null);const E=ye.getState(),N=E.getBuildMutationSeq(),C=E.buildSessionEpoch;try{if(await Promise.all([p(i.game,"latest",{forUrlImport:!0}),c(i.game),x(i.game)]),!w.current)return;const{build:v}=Jt(S),be=await m(v,{expectedMutationSeq:N,expectedSessionEpoch:C,isCancelled:()=>!w.current});if(!w.current)return;if(!be){U({ok:!1,presetId:i.id,text:Ue(t)});return}U({ok:!0,presetId:i.id,text:a(t,`已加载模板「${i.titleZh}」：${v.name}（${v.tree.allocatedNodeIds.length} 天赋点 / ${Object.keys(v.equipped).length} 件装备）`,`Loaded "${i.titleEn}": ${v.name} (${v.tree.allocatedNodeIds.length} passives, ${Object.keys(v.equipped).length} items)`,`已載入範本「${i.titleZhTw}」：${v.name}（${v.tree.allocatedNodeIds.length} 天賦點 / ${Object.keys(v.equipped).length} 件裝備）`)})}catch(v){if(!w.current)return;U({ok:!1,presetId:i.id,text:`${a(t,"模板加载失败","Failed to load preset","範本載入失敗")} · ${ht(v,t)}`})}finally{w.current&&ce(null)}},[Ce,ot]=r.useState(null),He=async i=>{const S=i==="xml"?pe:i==="url"?Je:ge,E=i==="xml"?qe:i==="url"?_:Z;try{await navigator.clipboard.writeText(S),ot(null),E(!0),setTimeout(()=>E(!1),1800)}catch{E(!1),ot(i)}},mt=Ce&&e.jsxs("label",{className:"block text-xs text-amber-300",children:[e.jsx("span",{role:"alert",children:a(t,"无法访问剪贴板，请手动复制下方内容。","Clipboard unavailable. Select and copy the text below.","無法存取剪貼簿，請手動複製下方內容。")}),e.jsx("textarea",{readOnly:!0,rows:3,onFocus:i=>i.currentTarget.select(),value:Ce==="xml"?pe:Ce==="url"?Je:ge,className:"pob-input mt-1 w-full rounded p-2 text-xs font-mono break-all"})]}),ze=async i=>{await Promise.all([p("poe2",i||"latest",{forUrlImport:!0}),c("poe2"),x("poe2"),Promise.resolve(u("poe2",t)).catch(()=>{})])},Lt=async i=>{Ee(),at(!0);try{return await m(i,{autoPickBestSkill:!0})}finally{w.current&&at(!1)}},$t=async(i,S,E)=>{var f;const{isCancelled:N}=S,C=d.trim()||(typeof window<"u"?`${window.location.origin}/api/proxy`:"");if(vt(i)){if(E){const j=await xt(()=>import("./webpob-data-zIVqZUgS.js").then(oe=>oe.d2),[]);await Promise.all([j.loadOfficialTree("poe2","/data"),j.loadOfficialClasses("poe2","/data"),j.loadOfficialGems("poe2","/data"),j.loadOfficialBaseItems("poe2","/data"),j.loadOfficialUniques("poe2","/data"),j.loadOfficialPoe2Runes("/data")])}else await ze("latest");if(N())return;let ae=De(i,{locale:t});if(ae.diagnostics.skippedPassives.length>0){if(E?await(await xt(async()=>{const{loadOfficialTree:j}=await import("./webpob-data-zIVqZUgS.js").then(oe=>oe.d2);return{loadOfficialTree:j}},[])).loadOfficialTree("poe2","/data","0_5"):await ze("0_5"),N())return;ae=De(i,{locale:t})}return{kind:"planner",...ae}}if(Kt(i)){if(E){const ae=await Ht(i,C),j=((f=xa(ae))==null?void 0:f.skippedGemsCount)??0;return{kind:"wegameReference",build:ae.build,skippedGemsCount:j}}return await Promise.all([p("poe2","latest",{forUrlImport:!0}),c("poe2"),x("poe2")]),N()?void 0:{kind:"wegame",...await Yt(i,C)}}if(ea(i))return E?{kind:"worker",...await zt(i,C)}:{kind:"maxroll",build:await ba(i,C,{ensureOfficialDataLoaded:(j,oe)=>p(j,oe,{forUrlImport:!0}),ensureBuildCodecDataLoaded:c,ensureSecondaryDataLoaded:x})};const v=Ut(i);if(v){z(!0),$({ok:!1,text:a(t,`检测到 poe.ninja 角色详情页链接（${v.game.toUpperCase()} · ${v.character}）。poe.ninja 受 Cloudflare 人机校验防护，无法直接抓取网页；请在浏览器中打开该页面，点击「Copy PoB code」复制 PoB 分享码后直接粘贴导入。`,`Detected a poe.ninja character webpage (${v.game.toUpperCase()} · ${v.character}). poe.ninja is protected behind Cloudflare verification and cannot be fetched directly; open the page in your browser, click "Copy PoB code", and paste the PoB code directly into WebPoB.`,`偵測到 poe.ninja 角色詳情頁連結（${v.game.toUpperCase()} · ${v.character}）。poe.ninja 受 Cloudflare 人機驗證防護，無法直接擷取網頁；請在瀏覽器中開啟該頁面，點擊「Copy PoB code」複製 PoB 分享碼後直接貼上匯入。`)});return}const be=/^https?:\/\//i.test(i)?await Vt(i,C):i;if(N())return;const{build:fe,game:A}=await Xt(be);return!E&&!N()&&await Promise.all([p(A,fe.tree.treeVersion||"latest",{forUrlImport:!0}),c(A),x(A)]),{kind:"worker",build:fe}},Gt=()=>_e(g,void 0,!0),_e=async(i,S,E=!1)=>{const N=pa(i??g);if(!N){z(!0),$({ok:!1,text:H(t,"import.pasteCodePlaceholder")}),S&&w.current&&b.current===S.opId&&(b.current=null,X(!1));return}const C=ye.getState(),v=S??Oe.begin(C.getBuildMutationSeq(),C.buildSessionEpoch,()=>w.current),{opId:be,isCancelled:fe}=v;b.current=be,X(!0),$(null),ke(null);try{const A=await $t(N,v,E);if(!A||fe())return;const{build:f}=A;if(E){const j=A.kind==="planner"?A.diagnostics.skippedPassives.length:0,oe=A.kind==="planner"?A.diagnostics.skippedGems.length:A.kind==="wegameReference"?A.skippedGemsCount:0,Dt=j||oe?{skippedPassivesCount:j,skippedGemsCount:oe}:void 0,ct=()=>{const pt=ye.getState();return!fe()&&pt.buildSessionEpoch===v.expectedSessionEpoch&&pt.getBuildMutationSeq()===v.expectedMutationSeq};if(!ct()||(ga(f,f.name,Dt),!ct()))return;z(!1),B(""),ye.getState().setActiveTab("compare");return}const ae=await ua(j=>m(f,j),v,A.kind==="worker"?{}:{autoPickBestSkill:!0,...A.kind==="wegame"&&{reconcileCharacterSkills:!0}});if(ae==="cancelled")return;if(z(!1),ae==="rejected"){$({ok:!1,text:Ue(t)});return}if(A.kind==="planner"){const{diagnostics:j}=A;ke({skippedGems:j.skippedGems,planner:!0}),$({ok:!0,text:Qe(f.name,j,t),plannerSummary:{name:f.name,diagnostics:j}})}else A.kind==="wegame"?(ke({skippedGems:A.skippedGems,planner:!1}),$({ok:!0,text:a(t,`已导入 WeGame 国服角色：${f.name}（${f.tree.allocatedNodeIds.length} 天赋点 / ${Object.keys(f.equipped).length} 件装备 / ${f.skills.length} 组技能）`,`Imported WeGame PoE 2 build: ${f.name} (${f.tree.allocatedNodeIds.length} passives / ${Object.keys(f.equipped).length} items / ${f.skills.length} skill groups)`,`已匯入 WeGame 國服角色：${f.name}（${f.tree.allocatedNodeIds.length} 點天賦 / ${Object.keys(f.equipped).length} 件裝備 / ${f.skills.length} 組技能）`)})):A.kind==="maxroll"?$({ok:!0,text:a(t,`已导入 Maxroll PoE 2 Planner：${f.name}（${f.tree.allocatedNodeIds.length} 天赋点 / ${Object.keys(f.equipped).length} 件装备 / ${f.skills.length} 组技能）`,`Imported Maxroll PoE 2 Planner: ${f.name} (${f.tree.allocatedNodeIds.length} passives / ${Object.keys(f.equipped).length} items / ${f.skills.length} skill groups)`,`已匯入 Maxroll PoE 2 Planner：${f.name}（${f.tree.allocatedNodeIds.length} 點天賦 / ${Object.keys(f.equipped).length} 件裝備 / ${f.skills.length} 組技能）`)}):$({ok:!0,text:`${H(t,"import.success")} (${f.name})`});B("")}catch(A){if(fe())return;z(!0),$({ok:!1,text:`${H(t,"import.error")} ${ht(A,t)}`})}finally{w.current&&b.current===be&&(b.current=null,X(!1))}},Tt=async()=>{const i=ye.getState(),S=Oe.begin(i.getBuildMutationSeq(),i.buildSessionEpoch,()=>w.current),{opId:E,isCancelled:N}=S;b.current=E,X(!0),$(null);let C;try{C=await navigator.clipboard.readText()}catch{if(N())return;b.current=null,X(!1),g.trim()||z(!0),$({ok:!1,text:a(t,"无法读取剪贴板，请手动粘贴后导入。","Clipboard access blocked. Paste the text manually, then import.","無法讀取剪貼簿，請手動貼上後匯入。")});return}if(!N()){if(!ha(C)){b.current=null,X(!1),g.trim()||z(!0),$({ok:!1,text:a(t,"剪贴板为空，请先复制分享码或链接。","Clipboard is empty. Copy a share code or link first.","剪貼簿是空的，請先複製分享碼或連結。")});return}B(C),z(!1),await _e(C,S)}},dt=async({build:i,skippedGems:S})=>{const E=await m(i,{autoPickBestSkill:!0,reconcileCharacterSkills:!0,isCancelled:()=>!w.current});if(!w.current)return!1;if(!E)return J({ok:!1,text:Ue(t)}),!1;xe(S);const N=i.tree.allocatedNodeIds.length,C=Object.keys(i.equipped).length;return J({ok:!0,text:a(t,`已导入角色 ${i.name}（${N} 点天赋 / ${C} 件装备）`,`Imported ${i.name} (${N} passives, ${C} items)`,`已匯入角色 ${i.name}（${N} 點天賦 / ${C} 件裝備）`)}),!0},_t=async()=>{Ee(),Pe(!0),J(null),xe([]);try{const i=d.trim()||`${window.location.origin}/api/proxy`;await Promise.all([p(s.game,"latest"),c(s.game),x(s.game)]);const S=await qt({realm:F,accountName:ne,characterName:Y,game:s.game,corsProxyBase:i});await dt(S)}catch(i){if(i instanceof Wt){const{text:S,openZeroProxy:E}=Ea(i,t,s.game);E&&Ne(!0),J({ok:!1,text:S})}else J({ok:!1,text:a(t,"角色拉取失败，请稍后重试。","Character fetch failed. Try again later.","角色擷取失敗，請稍後重試。")})}finally{Pe(!1)}},Ot=async()=>{Ee(),J(null),xe([]),Pe(!0);try{await Promise.all([p(s.game,"latest"),c(s.game),x(s.game)]);const i=Zt(V?{game:"poe2",itemsJson:q.trim()}:{game:"poe1",characterName:Y.trim()||void 0,passivesJson:he.trim()||void 0,itemsJson:o.trim()||void 0});if(!await dt(i))return;V?we(""):(Re(""),P(""))}catch{J({ok:!1,text:a(t,"角色 JSON 导入失败。请确认已粘贴完整的角色 JSON。","Character JSON import failed. Check that you pasted the complete character JSON.","角色 JSON 匯入失敗。請確認已貼上完整的角色 JSON。")})}finally{Pe(!1)}};return e.jsxs("div",{className:"experience-page max-w-5xl space-y-5",children:[e.jsxs("div",{className:"flex flex-wrap gap-2 items-center justify-between",children:[e.jsx("h2",{className:"text-lg font-semibold text-[var(--lit)]",children:H(t,"import.title")}),e.jsxs("button",{type:"button","data-testid":"import-tab-open-library-btn",onClick:()=>h("saved"),className:"experience-button text-xs",children:[a(t,"本地 BD 库","Local Build Library","本地 BD 庫")," (",n,")"]})]}),e.jsxs("div",{className:"pob-panel pob-import-source p-4 space-y-3 [overflow-wrap:anywhere]",children:[e.jsxs("div",{className:"flex flex-wrap items-center justify-between gap-2",children:[e.jsxs("h3",{id:"build-import-title",className:"text-sm font-bold text-[var(--lit)] flex items-center gap-1.5",children:[e.jsx(Ye,{className:"w-4 h-4 text-[var(--pob-gold)] shrink-0"}),a(t,"导入 PoB 分享码 / poe.ninja / 链接","Import PoB Code / poe.ninja / Link","匯入 PoB 分享碼 / poe.ninja / 連結")]}),e.jsxs("span",{className:"text-[11px] text-[var(--muted)]",children:[a(t,"支持","Supports","支援")," PoE 1 / PoE 2 · PoB XML · .build"]})]}),e.jsxs("div",{"data-testid":"poe-ninja-import-guide",className:"border-l-2 border-[#6d5b41] pl-3 py-0.5 text-xs leading-relaxed text-[#adb7c9]",children:[e.jsx("h4",{className:"font-semibold text-[#e2e5ed]",children:a(t,"从 poe.ninja 导入 BD","Import a build from poe.ninja","從 poe.ninja 匯入 BD")}),e.jsxs("ol",{className:"mt-1 list-decimal ps-4 space-y-0.5 marker:text-[#cfb083]",children:[e.jsx("li",{children:a(t,"打开 poe.ninja（PoE 2 / PoE 1）任意角色 BD 页面。","Open any PoE 2 or PoE 1 character build on poe.ninja.","開啟 poe.ninja（PoE 2 / PoE 1）任一角色 BD 頁面。")}),e.jsxs("li",{children:[a(t,"点击页面中的「","Click ","點擊頁面中的「"),e.jsx("strong",{className:"text-[#e2e5ed]",children:"Copy PoB code"}),a(t,"」按钮，或复制 poe.ninja/poe2/pob/...、pobb.in/... 链接。"," on the page, or copy a poe.ninja/poe2/pob/... or pobb.in/... link.","」按鈕，或複製 poe.ninja/poe2/pob/...、pobb.in/... 連結。")]}),e.jsx("li",{children:a(t,"粘贴到下方输入框，或点「粘贴并导入」。WebPoB 会自动识别 PoE 2 / PoE 1 与天赋树版本。","Paste below or click “Paste & Import”. WebPoB detects the game and passive tree version automatically.","貼到下方輸入框，或點「貼上並匯入」。WebPoB 會自動辨識 PoE 2 / PoE 1 與天賦樹版本。")})]})]}),e.jsx("textarea",{rows:5,ref:D,"data-testid":"main-build-import-input","aria-labelledby":"build-import-title","aria-invalid":Q?!0:void 0,"aria-keyshortcuts":"Control+Enter Meta+Enter",spellCheck:!1,disabled:te,value:g,onChange:i=>{B(i.target.value),z(!1),$(null)},onKeyDown:i=>{i.key==="Enter"&&(i.ctrlKey||i.metaKey)&&!i.nativeEvent.isComposing&&(i.preventDefault(),_e())},placeholder:H(t,"import.pasteCodePlaceholder"),className:"pob-input pob-import-textarea block w-full"}),me&&e.jsx("span",{role:"status","data-testid":"import-input-kind-badge",className:`inline-block max-w-full rounded-xl border px-2 py-0.5 text-[11px] ${Qa[me.tone]}`,children:me.text}),e.jsxs("div",{className:"flex flex-wrap items-center gap-2",children:[e.jsxs("button",{type:"button",disabled:te||!g.trim(),onClick:()=>void _e(),className:"pob-primary inline-flex items-center gap-1.5 px-4 py-2 text-xs cursor-pointer",children:[ue&&e.jsx(Ae,{className:"w-3.5 h-3.5 animate-spin"}),H(t,"import.importBtn")]}),e.jsxs("button",{type:"button","data-testid":"import-paste-clipboard-btn",disabled:te,onClick:()=>void Tt(),className:"experience-button font-semibold",children:[e.jsx(Ia,{className:"w-3.5 h-3.5 text-sky-300"}),a(t,"粘贴并导入","Paste & Import","貼上並匯入")]}),e.jsx("button",{type:"button","data-testid":"import-as-compare-btn",disabled:te||!g.trim(),onClick:()=>void Gt(),className:"experience-button font-semibold",children:a(t,"作为对比导入","Import as Comparison","作為對比匯入")}),e.jsx("kbd",{className:"hidden sm:inline text-[11px] text-zinc-400",children:"Ctrl/Cmd+Enter"}),e.jsxs("button",{type:"button","data-testid":"import-proxy-toggle","aria-expanded":W,onClick:()=>ie(i=>!i),className:"inline-flex items-center gap-1 py-1 text-[11px] text-zinc-400 hover:text-zinc-200 cursor-pointer sm:ms-auto",children:[W?e.jsx(et,{className:"w-3.5 h-3.5"}):e.jsx(yt,{className:"w-3.5 h-3.5"}),a(t,"高级：自定义 CORS 代理","Advanced: Custom CORS proxy","進階：自訂 CORS 代理")]})]}),W&&e.jsxs("label",{className:"flex flex-col gap-1.5 text-[11px] text-zinc-400",children:[H(t,"import.proxyUrl"),e.jsx("input",{type:"text",value:d,onChange:i=>y(i.target.value),placeholder:"https://your-worker.workers.dev",className:"pob-input px-2.5 py-1.5 text-xs w-full min-w-0"})]}),G&&e.jsx("div",{role:G.ok?"status":"alert",className:`text-xs break-words [overflow-wrap:anywhere] ${G.ok?"text-emerald-400":"text-[#ff8c91]"}`,children:G.plannerSummary?Qe(G.plannerSummary.name,G.plannerSummary.diagnostics,t):G.text}),(G==null?void 0:G.ok)&&se&&e.jsx(tt,{game:"poe2",...se,locale:t,testId:"import-skipped-gems"})]}),e.jsxs("div",{className:"pob-panel rounded-lg p-4 space-y-3",children:[e.jsxs("div",{className:"flex items-center justify-between flex-wrap gap-2",children:[e.jsxs("h3",{className:"text-xs font-bold text-amber-300 flex items-center gap-1.5",children:[e.jsx(Rt,{className:"w-4 h-4"}),H(t,"import.shareCode")]}),e.jsxs("div",{className:"flex flex-wrap items-center gap-2",children:[e.jsxs("button",{type:"button",onClick:()=>void He("url"),className:"flex items-center gap-1.5 px-3 py-1 rounded text-xs font-semibold bg-sky-500/20 hover:bg-sky-500/30 text-sky-200 border border-sky-500/40 cursor-pointer",children:[re?e.jsx(Ie,{className:"w-3.5 h-3.5 text-emerald-300"}):e.jsx(ka,{className:"w-3.5 h-3.5"}),re?H(t,"import.copied"):a(t,"复制直达链接","Copy Share URL")]}),e.jsxs("button",{type:"button",onClick:()=>void He("code"),className:"flex items-center gap-1.5 px-3 py-1 rounded text-xs font-semibold bg-amber-500/20 hover:bg-amber-500/30 text-amber-200 border border-amber-500/40 cursor-pointer",children:[M?e.jsx(Ie,{className:"w-3.5 h-3.5"}):e.jsx(Me,{className:"w-3.5 h-3.5"}),M?H(t,"import.copied"):H(t,"import.copy")]})]})]}),Ce!=="xml"&&mt,e.jsx("textarea",{readOnly:!0,rows:3,value:ge,onFocus:i=>i.currentTarget.select(),className:"pob-input w-full p-3 text-xs font-mono break-all"})]}),V&&e.jsx("fieldset",{disabled:te,className:"min-w-0",children:e.jsx(Da,{locale:t,build:s,shareUrl:Je,onImportBuild:Lt,onUpdatePlannerMeta:k,onSetPlannerSlotNote:I,ensurePoe2DataReady:ze})}),e.jsxs("div",{"data-testid":"character-import-panel",className:"pob-panel rounded-lg p-4 space-y-3",children:[e.jsxs("div",{className:"flex items-center justify-between flex-wrap gap-2",children:[e.jsxs("h3",{className:"text-xs font-bold text-sky-300 flex items-center gap-1.5",children:[e.jsx(va,{className:"w-4 h-4 shrink-0"}),a(t,"官方角色导入","Import Character Profile","官方角色匯入")]}),e.jsxs("div",{className:"flex flex-wrap items-center gap-1 text-[11px]",children:[e.jsx("button",{type:"button","aria-pressed":F==="pc",onClick:()=>{ve("pc"),J(null)},className:`px-2 py-0.5 rounded border cursor-pointer ${F==="pc"?"bg-sky-500/20 border-sky-400/60 text-sky-200":"bg-[#121623] border-[#252c40] text-zinc-400"}`,children:a(t,"国际服 (GGG)","International (GGG)","國際服 (GGG)")}),e.jsx("button",{type:"button","aria-pressed":F==="tencent",onClick:()=>{ve("tencent"),J(null)},className:`px-2 py-0.5 rounded border cursor-pointer ${F==="tencent"?"bg-amber-500/20 border-amber-400/60 text-amber-200":"bg-[#121623] border-[#252c40] text-zinc-400"}`,children:a(t,"国服 (腾讯)","Tencent CN","國服 (騰訊)")})]})]}),V&&e.jsxs("div",{className:`space-y-2 rounded border px-3 py-2 text-xs leading-relaxed ${F==="pc"?"bg-sky-500/10 border-sky-500/30 text-sky-100":"bg-amber-500/10 border-amber-500/30 text-amber-100"}`,children:[F==="pc"?e.jsxs(e.Fragment,{children:[e.jsx("p",{children:it.explanation}),e.jsx("ol",{className:"list-decimal space-y-1 ps-5",children:it.options.map(i=>e.jsx("li",{children:i},i))})]}):e.jsx("p",{children:a(t,"请将 WeGame 降临助手生成的 PoE 2 国服角色分享链接粘贴到上方输入框，即可导入角色。","Paste the PoE 2 Tencent CN character share link from WeGame PoE 2 Helper in the main import box above.","請將 WeGame 降臨助手產生的 PoE 2 國服角色分享連結貼到上方輸入框，即可匯入角色。")}),e.jsx("button",{type:"button",onClick:Ze,className:"cursor-pointer rounded border border-current px-2.5 py-1 text-[11px] font-semibold hover:bg-white/10",children:a(t,"前往上方粘贴 PoB 码 / 分享链接","Go to PoB code / share link import","前往上方貼上 PoB 碼 / 分享連結")})]}),!V&&F==="tencent"&&e.jsx("div",{className:"rounded bg-amber-500/10 border border-amber-500/30 px-3 py-2 text-[11px] text-amber-100/90 leading-relaxed",children:a(t,"腾讯国服官网（poe.game.qq.com）即使角色档案公开，也需要登录 QQ 才能读取数据。请在浏览器登录官网后使用下方「免代理直连」，或在上方粘贴桌面版 PoB 分享码。","Tencent CN (poe.game.qq.com) requires QQ sign-in even for public profiles. Sign in on the official site and use Zero-Proxy Mode below, or paste a desktop PoB code above.","騰訊國服官網（poe.game.qq.com）即使角色檔案公開，也需要登入 QQ 才能讀取資料。請在瀏覽器登入官網後使用下方「免代理直連」，或在上方貼上桌面版 PoB 分享碼。")}),!V&&e.jsxs("div",{className:"grid grid-cols-1 gap-2 sm:grid-cols-3",children:[e.jsx("input",{type:"text","data-testid":"character-import-account",value:ne,onChange:i=>$e(i.target.value),placeholder:a(t,"账号名 (如 Player#1234)","Account Name (e.g. Player#1234)","帳號 (如 Player#1234)"),className:"pob-input min-w-0 rounded px-2.5 py-1.5 text-xs"}),e.jsx("input",{type:"text","data-testid":"character-import-name",value:Y,onChange:i=>Ge(i.target.value),placeholder:a(t,"角色名","Character Name","角色名稱"),className:"pob-input min-w-0 rounded px-2.5 py-1.5 text-xs"}),e.jsx("button",{type:"button","data-testid":"character-import-fetch",disabled:te||!ne.trim()||!Y.trim(),onClick:_t,className:"px-3 py-1.5 rounded text-xs font-semibold bg-sky-500/20 hover:bg-sky-500/30 text-sky-200 border border-sky-400/50 cursor-pointer disabled:opacity-50",children:L?"...":a(t,"在线拉取角色","Fetch Character","線上擷取角色")})]}),e.jsxs("details",{open:Te,onToggle:i=>Ne(i.currentTarget.open),"data-testid":"character-import-json",className:"rounded bg-[#0b0e15] border border-[#22283a] p-3 space-y-2",children:[e.jsx("summary",{className:"text-[11px] font-semibold text-zinc-300 cursor-pointer",children:V?a(t,"免代理直连：导入 PoE 2 OAuth 角色 JSON","Zero-Proxy Mode: Import PoE 2 OAuth Character JSON","免代理直連：匯入 PoE 2 OAuth 角色 JSON"):a(t,"免代理直连：粘贴官网 get-passive-skills / get-items JSON 导入","Zero-Proxy Mode: Paste get-passive-skills / get-items JSON directly","免代理直連：貼上官網 get-passive-skills / get-items JSON 匯入")}),We&&e.jsxs("div",{className:"pt-2 space-y-1.5",children:[e.jsx("p",{className:"text-[11px] text-zinc-400 leading-relaxed",children:a(t,"先在浏览器登录官网，点开下面两个链接，把网页里的文字全选复制并分别粘贴到下方两个框即可：","Log in to the official site in your browser, open both links below, then copy-paste each page JSON into the matching box:","先在瀏覽器登入官網，開啟下方兩個連結，將各頁的 JSON 複製並貼到對應的輸入框：")}),e.jsxs("div",{className:"flex flex-wrap gap-2",children:[e.jsx("a",{href:We.passivesUrl,target:"_blank",rel:"noopener noreferrer",className:"px-2.5 py-1 rounded text-[11px] font-medium bg-sky-500/15 hover:bg-sky-500/25 text-sky-200 border border-sky-400/40",children:a(t,"1. 打开天赋数据 ↗","1. Open Passives JSON ↗","1. 開啟天賦資料 ↗")}),e.jsx("a",{href:We.itemsUrl,target:"_blank",rel:"noopener noreferrer",className:"px-2.5 py-1 rounded text-[11px] font-medium bg-amber-500/15 hover:bg-amber-500/25 text-amber-200 border border-amber-400/40",children:a(t,"2. 打开装备数据 ↗","2. Open Items JSON ↗","2. 開啟裝備資料 ↗")})]})]}),V?e.jsxs("label",{className:"block space-y-1 pt-2 text-[11px] text-zinc-400",children:[e.jsx("span",{children:a(t,"粘贴桌面版 PoB 2 的 poe_api_response.json，或 api.pathofexile.com/character/poe2/<name> 的 OAuth 角色 JSON 响应。","Paste desktop PoB 2’s poe_api_response.json or the OAuth character JSON response from api.pathofexile.com/character/poe2/<name>.","貼上桌面版 PoB 2 的 poe_api_response.json，或 api.pathofexile.com/character/poe2/<name> 的 OAuth 角色 JSON 回應。")}),e.jsx("textarea",{rows:4,value:q,onChange:i=>we(i.target.value),placeholder:"poe_api_response.json",className:"pob-input block w-full rounded p-2 font-mono"})]}):e.jsxs("div",{className:"grid grid-cols-1 md:grid-cols-2 gap-2 pt-2",children:[e.jsx("textarea",{rows:3,value:he,onChange:i=>Re(i.target.value),placeholder:'{"hashes":[54447,57264,...]} (get-passive-skills JSON)',className:"pob-input min-w-0 rounded p-2 text-[11px] font-mono"}),e.jsx("textarea",{rows:3,value:o,onChange:i=>P(i.target.value),placeholder:'{"character":{"name":"...","class":"Elementalist","level":95},"items":[...]} (get-items JSON)',className:"pob-input min-w-0 rounded p-2 text-[11px] font-mono"})]}),e.jsx("div",{className:"flex justify-end",children:e.jsx("button",{type:"button",disabled:te||(V?!q.trim():!he.trim()&&!o.trim()),onClick:Ot,className:"px-3 py-1 rounded text-xs font-semibold bg-emerald-500/20 hover:bg-emerald-500/30 text-emerald-200 border border-emerald-400/50 cursor-pointer disabled:opacity-50",children:a(t,"解析 JSON 并导入角色","Parse & Import Character JSON","解析 JSON 並匯入角色")})})]}),ee&&e.jsx("div",{role:ee.ok?"status":"alert",className:`text-xs ${ee.ok?"text-emerald-400":"text-[#ff8c91]"}`,children:ee.text}),(ee==null?void 0:ee.ok)&&e.jsx(tt,{game:s.game,skippedGems:le,locale:t,testId:"char-import-skipped-gems"})]}),e.jsxs("div",{className:"pob-panel rounded-lg p-4 space-y-3",children:[e.jsxs("div",{className:"flex items-center justify-between flex-wrap gap-2",children:[e.jsxs("h3",{className:"text-xs font-bold text-amber-300 flex items-center gap-1.5",children:[e.jsx(Ra,{className:"w-4 h-4"}),a(t,"经典构筑模板库（一键加载）","Curated Build Presets"),e.jsxs("span",{className:"text-[10px] font-mono font-normal text-zinc-500",children:["(",rt.length,"/",Ke.length,")"]})]}),e.jsx("div",{className:"flex items-center gap-1 text-[11px]",children:[["all",a(t,"全部","All")],["poe1","PoE 1"],["poe2","PoE 2"]].map(([i,S])=>e.jsx("button",{type:"button",onClick:()=>de(i),className:`px-2.5 py-0.5 rounded-full border cursor-pointer transition ${T===i?"bg-amber-500/20 border-amber-400/60 text-amber-200":"bg-[#121623] border-[#252c40] text-zinc-400 hover:text-zinc-200"}`,children:S},i))})]}),e.jsx("div",{className:"grid grid-cols-1 md:grid-cols-2 gap-2.5",children:rt.map(i=>{const S=i.game==="poe2",E=je===i.id,N=(K==null?void 0:K.presetId)===i.id?K:null;return e.jsxs("div",{className:`rounded-md border bg-[#0f131e] p-3 space-y-2 transition ${N!=null&&N.ok?"border-emerald-500/50":S?"border-sky-500/30 hover:border-sky-400/60":"border-amber-500/30 hover:border-amber-400/60"}`,children:[e.jsxs("div",{className:"flex items-start justify-between gap-2",children:[e.jsxs("div",{className:"min-w-0",children:[e.jsx("div",{className:"flex items-center gap-1.5",children:e.jsx("span",{className:`text-[10px] font-bold px-1.5 py-0.5 rounded uppercase border ${S?"bg-sky-500/20 text-sky-300 border-sky-500/40":"bg-amber-500/20 text-amber-300 border-amber-500/40"}`,children:i.versionLabel})}),e.jsx("div",{className:"text-sm font-semibold text-zinc-100 mt-1 truncate",children:a(t,i.titleZh,i.titleEn,i.titleZhTw)}),e.jsx("div",{className:"text-[11px] text-zinc-400 truncate",children:a(t,i.roleZh,i.roleEn,i.roleZhTw)})]}),e.jsxs("button",{type:"button","data-testid":`import-preset-${i.id}`,disabled:te,onClick:()=>void Bt(i),className:`inline-flex items-center gap-1 px-2.5 py-1 rounded text-[11px] font-semibold border shrink-0 cursor-pointer transition disabled:opacity-50 ${S?"bg-sky-500/20 hover:bg-sky-500/30 text-sky-200 border-sky-500/50":"bg-amber-500/20 hover:bg-amber-500/30 text-amber-200 border-amber-500/50"}`,children:[E?e.jsx(Ae,{className:"w-3 h-3 animate-spin"}):e.jsx(Ye,{className:"w-3 h-3"}),E?a(t,"加载中","Loading"):a(t,"加载模板","Load")]})]}),e.jsx("div",{className:"flex flex-wrap gap-1",children:(t==="en"?i.tagsEn:t==="zh-TW"?i.tagsZhTw:i.tagsZh).map(C=>e.jsx("span",{className:"text-[10px] px-1.5 py-0.5 rounded bg-[#161c2b] border border-[#2a3147] text-zinc-300",children:C},C))}),N&&e.jsxs("div",{className:`flex items-start gap-1 text-[11px] ${N.ok?"text-emerald-400":"text-rose-400"}`,children:[N.ok?e.jsx(wa,{className:"w-3.5 h-3.5 mt-0.5 shrink-0"}):e.jsx(Na,{className:"w-3.5 h-3.5 mt-0.5 shrink-0"}),e.jsx("span",{children:N.text})]})]},i.id)})}),e.jsx("div",{className:"text-[10px] text-zinc-500",children:a(t,"每个模板都经过官方 PoE 1 3.30 / PoE 2 1.0 数据校验，加载后可直接在天赋树、技能与装备页继续微调。","Every preset is validated against official PoE 1 3.30 / PoE 2 1.0 data; refine it further on the Tree, Skills and Items tabs after loading.","每個範本都經過官方 PoE 1 3.30 / PoE 2 1.0 資料校驗，載入後可直接在天賦樹、技能與裝備頁繼續微調。")})]}),e.jsxs("div",{className:"pob-panel rounded-lg p-4 space-y-2.5",children:[e.jsx("h3",{className:"text-xs font-bold text-amber-300",children:H(t,"import.sampleBuilds")}),e.jsxs("div",{className:"flex flex-wrap gap-2",children:[e.jsx("button",{type:"button",disabled:te,onClick:()=>void lt("poe1"),className:"px-3 py-1.5 rounded text-xs bg-amber-600/20 hover:bg-amber-600/30 text-amber-200 border border-amber-500/40 cursor-pointer",children:a(t,"PoE 1 — 女巫元素使电弧","PoE 1 — Elementalist Arc","PoE 1 — 女巫元素使電弧")}),e.jsx("button",{type:"button",disabled:te,onClick:()=>void lt("poe2"),className:"px-3 py-1.5 rounded text-xs bg-sky-600/20 hover:bg-sky-600/30 text-sky-200 border border-sky-500/40 cursor-pointer",children:a(t,"PoE 2 — 风暴编织者大法师电球","PoE 2 — Stormweaver Archmage Spark","PoE 2 — 風暴編織者大法師電球")})]})]}),e.jsxs("div",{className:"pob-panel rounded-lg p-4 space-y-2.5",children:[e.jsxs("div",{className:"flex items-center justify-between flex-wrap gap-2",children:[e.jsxs("button",{type:"button",onClick:()=>Fe(i=>!i),className:"flex items-center gap-1.5 text-xs font-bold text-zinc-200 cursor-pointer",children:[Be?e.jsx(et,{className:"w-3.5 h-3.5"}):e.jsx(yt,{className:"w-3.5 h-3.5"}),e.jsx(Pa,{className:"w-4 h-4 text-sky-300"}),a(t,"查看 / 复制 PoB XML 源码","Inspect Raw PoB XML")]}),e.jsxs("div",{className:"flex flex-wrap items-center gap-2 text-[11px] font-mono text-zinc-400",children:[e.jsx("span",{children:a(t,`${st} 行`,`${st} lines`)}),e.jsx("span",{className:"text-zinc-600",children:"·"}),e.jsxs("span",{children:[(nt/1024).toFixed(2)," KB (",nt.toLocaleString()," B)"]}),e.jsxs("button",{type:"button",onClick:()=>void He("xml"),className:"inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] font-sans font-semibold bg-sky-500/15 hover:bg-sky-500/25 text-sky-200 border border-sky-500/40 cursor-pointer",children:[Le?e.jsx(Ie,{className:"w-3 h-3 text-emerald-300"}):e.jsx(Me,{className:"w-3 h-3"}),Le?a(t,"已复制","Copied"):a(t,"复制 XML","Copy XML")]})]})]}),Ce==="xml"&&mt,Be&&e.jsx("pre",{className:"p-3 rounded bg-[#0a0c12] border border-[#222838] text-[11px] font-mono text-zinc-400 overflow-auto max-h-96 leading-relaxed",children:pe})]})]})}export{ii as ImportExportTab};
