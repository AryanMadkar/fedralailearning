/* ═══════════════════════════════════════════════════════════════
   FedLearn — AI-themed Frontend  |  Alpine.js + GSAP
═══════════════════════════════════════════════════════════════ */

dayjs.extend(window.dayjs_plugin_relativeTime);

const API_BASE = '/api/v1';
let accuracyChart = null;
let contributionChart = null;

/* ── Toast ────────────────────────────────────────────────────── */
function showToast(msg, type = 'success') {
  const id   = 'toast-' + Date.now();
  const icons = {
    success: '<svg class="w-4 h-4 flex-shrink-0" fill="none" viewBox="0 0 24 24" stroke-width="2" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" d="M9 12.75L11.25 15 15 9.75M21 12a9 9 0 11-18 0 9 9 0 0118 0z"/></svg>',
    error:   '<svg class="w-4 h-4 flex-shrink-0" fill="none" viewBox="0 0 24 24" stroke-width="2" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" d="M12 9v3.75m9-.75a9 9 0 11-18 0 9 9 0 0118 0zm-9 3.75h.008v.008H12v-.008z"/></svg>',
    info:    '<svg class="w-4 h-4 flex-shrink-0" fill="none" viewBox="0 0 24 24" stroke-width="2" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" d="M11.25 11.25l.041-.02a.75.75 0 011.063.852l-.708 2.836a.75.75 0 001.063.853l.041-.021M21 12a9 9 0 11-18 0 9 9 0 0118 0zm-9-3.75h.008v.008H12V8.25z"/></svg>',
  };
  const colors = {
    success: 'border-[#00ff9d]/30 bg-[#00ff9d]/10 text-[#00ff9d]',
    error:   'border-red-500/30 bg-red-500/10 text-red-400',
    info:    'border-[#00e5ff]/30 bg-[#00e5ff]/10 text-[#00e5ff]',
  };
  const wrap = document.createElement('div');
  wrap.id = id;
  wrap.innerHTML = `<div class="flex items-center gap-3 rounded-2xl border ${colors[type] || colors.info} px-4 py-3 text-sm font-medium shadow-2xl backdrop-blur-xl pointer-events-auto" style="min-width:240px;max-width:340px;">${icons[type] || icons.info}<span>${msg}</span></div>`;
  document.getElementById('toast-container')?.appendChild(wrap);
  gsap.fromTo(wrap, { x: 60, opacity: 0 }, { x: 0, opacity: 1, duration: 0.45, ease: 'back.out(1.4)' });
  setTimeout(() => {
    gsap.to(wrap, { x: 60, opacity: 0, duration: 0.3, ease: 'power2.in', onComplete: () => wrap.remove() });
  }, 3600);
}

/* ── Auth form ────────────────────────────────────────────────── */
function authForm() {
  return {
    isLogin: true, loading: false, error: '',
    fields: { name: '', email: '', password: '', role: 'member' },
    async submit() {
      this.error = ''; this.loading = true;
      try {
        const endpoint = this.isLogin ? '/auth/login' : '/auth/register';
        const payload  = this.isLogin
          ? { email: this.fields.email, password: this.fields.password }
          : { name: this.fields.name, email: this.fields.email, password: this.fields.password, role: this.fields.role };
        const res  = await fetch(API_BASE + endpoint, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(payload) });
        const data = await res.json();
        if (!res.ok) throw new Error(data.error || 'Unknown error');
        if (data.token) {
          localStorage.setItem('jwt_token', data.token);
          if (data.user?.name) localStorage.setItem('user_name', data.user.name);
          window.location.reload();
        } else if (!this.isLogin) { this.isLogin = true; await this.submit(); }
      } catch (err) { this.error = err.message; }
      finally { this.loading = false; }
    }
  };
}

/* ── Main app ─────────────────────────────────────────────────── */
function app() {
  return {
    isAuthenticated: false, loading: true,
    user: {}, team: null, members: [], leader: null, model: null, history: [],
    page: 'dashboard', sidebarOpen: false,

    teamForm:   { name: '', loading: false, error: '' },
    memberForm: { email: '', loading: false, error: '' },
    modelForm:  { name: '', file: null, loading: false, error: '' },
    paramsForm: { raw: '{}', loading: false, error: '' },
    trainForm:  { target: '', file: null, loading: false, error: '', result: null },

    navLinks: [
      { name: 'Dashboard', href: 'dashboard', icon: '<svg fill="none" viewBox="0 0 24 24" stroke-width="1.5" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" d="M3.75 6A2.25 2.25 0 016 3.75h2.25A2.25 2.25 0 0110.5 6v2.25a2.25 2.25 0 01-2.25 2.25H6a2.25 2.25 0 01-2.25-2.25V6zM3.75 15.75A2.25 2.25 0 016 13.5h2.25a2.25 2.25 0 012.25 2.25V18a2.25 2.25 0 01-2.25 2.25H6A2.25 2.25 0 013.75 18v-2.25zM13.5 6a2.25 2.25 0 012.25-2.25H18A2.25 2.25 0 0120.25 6v2.25A2.25 2.25 0 0118 10.5h-2.25a2.25 2.25 0 01-2.25-2.25V6zM13.5 15.75a2.25 2.25 0 012.25-2.25H18a2.25 2.25 0 012.25 2.25V18A2.25 2.25 0 0118 20.25h-2.25A2.25 2.25 0 0113.5 18v-2.25z" /></svg>' },
      { name: 'Team',      href: 'team',      icon: '<svg fill="none" viewBox="0 0 24 24" stroke-width="1.5" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" d="M15 19.128a9.38 9.38 0 002.625.372 9.337 9.337 0 004.121-.952 4.125 4.125 0 00-7.533-2.493M15 19.128v-.003c0-1.113-.285-2.16-.786-3.07M15 19.128v.106A12.318 12.318 0 018.624 21c-2.331 0-4.512-.645-6.374-1.766l-.001-.109a6.375 6.375 0 0111.964-3.07M12 6.375a3.375 3.375 0 11-6.75 0 3.375 3.375 0 016.75 0zm8.25 2.25a2.625 2.625 0 11-5.25 0 2.625 2.625 0 015.25 0z" /></svg>' },
      { name: 'Model',     href: 'model',     icon: '<svg fill="none" viewBox="0 0 24 24" stroke-width="1.5" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" d="M9.75 3.104v5.714a2.25 2.25 0 01-.659 1.591L5 14.5M9.75 3.104c-.251.023-.501.05-.75.082m.75-.082a24.301 24.301 0 014.5 0m0 0v5.714c0 .597.237 1.17.659 1.591L19.8 15.3M14.25 3.104c.251.023.501.05.75.082M19.8 15.3l-1.57.393A9.065 9.065 0 0112 15a9.065 9.065 0 00-6.23-.693L5 14.5m14.8.8 1.402 1.402c1 1 .03 2.798-1.338 2.798a1.9 1.9 0 01-1.342-.557L5.795 10.43A2.25 2.25 0 015.25 8.5V6a2.25 2.25 0 012.25-2.25h9A2.25 2.25 0 0118.75 6v2.5a2.25 2.25 0 01-.549 1.486" /></svg>' },
      { name: 'Training',  href: 'training',  icon: '<svg fill="none" viewBox="0 0 24 24" stroke-width="1.5" stroke="currentColor"><path stroke-linecap="round" stroke-linejoin="round" d="M3.75 12h16.5m-16.5 3.75h16.5M3.75 19.5h16.5M5.625 4.5h12.75a1.875 1.875 0 010 3.75H5.625a1.875 1.875 0 010-3.75z" /></svg>' },
    ],

    get pageTitle() { return { dashboard:'Dashboard', team:'Team', model:'Model', training:'Training' }[this.page] || 'FedLearn'; },
    get isLeader()  { return this.user.role === 'leader'; },
    get isMember()  { return this.user.role === 'member'; },
    get allMembers(){ const a=[...this.members]; if(this.leader&&!a.find(m=>m.id===this.leader.id))a.unshift(this.leader); return a; },

    async init() {
      this.loadToken();
      if (this.isAuthenticated) await this.fetchData();
      this.loading = false;
      if (typeof hideLoader === 'function') hideLoader();
      await this.$nextTick();
      this.animatePage();
      this.initCardSpotlight();
      this.$watch('page', () => this.$nextTick(() => { this.animatePage(); this.initCardSpotlight(); if(this.page==='dashboard') this.updateCharts(); }));
      this.$watch('history', () => this.$nextTick(() => { this.updateCharts(); this.animateStats(); }));
    },

    loadToken() {
      const token = localStorage.getItem('jwt_token');
      if (!token) return;
      try {
        const p = JSON.parse(atob(token.split('.')[1]));
        if (p.exp * 1000 > Date.now()) {
          this.isAuthenticated = true;
          this.user = { id: p.user_id, email: p.email, role: p.role, teamId: p.team_id||'', name: localStorage.getItem('user_name')||p.email };
        } else this.logout();
      } catch { this.logout(); }
    },

    async fetchData() {
      // Refresh the JWT first so team_id is always current (covers the case where
      // a user was added to a team after their last login, or just created a team).
      try {
        const me = await this.api('/auth/me');
        if (me?.token) {
          localStorage.setItem('jwt_token', me.token);
          // Re-parse the stored token so this.user.teamId is up-to-date
          const p = JSON.parse(atob(me.token.split('.')[1]));
          this.user.teamId = p.team_id || '';
        }
        if (me?.user?.name) { this.user.name = me.user.name; localStorage.setItem('user_name', me.user.name); }
      } catch {}
      const self = await this.api(`/users/${this.user.id}`).catch(()=>null);
      if (self?.name) { this.user.name = self.name; localStorage.setItem('user_name', self.name); }
      const [td, md, hd] = await Promise.all([
        this.api('/teams/my').catch(()=>null),
        this.api('/models/current').catch(()=>null),
        this.api('/training/history').catch(()=>null),
      ]);
      if (td?.team) {
        this.team = td.team; this.members = (td.members||[]).filter(Boolean);
        if (td.team.leader_id) { const ld = await this.api(`/users/${td.team.leader_id}`).catch(()=>null); if(ld) this.leader=ld; }
        if (!this.user.teamId) this.user.teamId = td.team.id;
      }
      if (md?.id) { this.model=md; if(md.parameters) this.paramsForm.raw=JSON.stringify(md.parameters,null,2); }
      if (hd?.runs) this.history = hd.runs.sort((a,b)=>new Date(b.created_at)-new Date(a.created_at));
    },

    async api(endpoint, options={}) {
      const token = localStorage.getItem('jwt_token');
      if (!token) { this.logout(); return null; }
      options.headers = { ...options.headers, 'Authorization': `Bearer ${token}` };
      if (options.body && !(options.body instanceof FormData)) options.headers['Content-Type']='application/json';
      const res = await fetch(API_BASE + endpoint, options);
      if (res.status===401) { this.logout(); return null; }
      if (!res.ok) { const e=await res.json().catch(()=>({error:'Request failed ('+res.status+')'})); throw new Error(e.error||'Request failed'); }
      return res.json();
    },

    logout() { localStorage.removeItem('jwt_token'); localStorage.removeItem('user_name'); window.location.reload(); },

    /* ── GSAP ────────────────────────────────────────────────── */
    animatePage() {
      const cards = document.querySelectorAll('.gsap-card');
      const stats = document.querySelectorAll('.gsap-stat');
      if (cards.length) gsap.fromTo(cards, {opacity:0,y:28,scale:0.97}, {opacity:1,y:0,scale:1,duration:0.55,stagger:0.07,ease:'power3.out',clearProps:'transform,opacity'});
      if (stats.length) gsap.fromTo(stats, {opacity:0,y:16}, {opacity:1,y:0,duration:0.4,stagger:0.06,ease:'back.out(1.5)',clearProps:'transform,opacity'});
    },
    animateStats() {
      document.querySelectorAll('[data-counter]').forEach(el => {
        const target=parseFloat(el.dataset.counter)||0, dec=parseInt(el.dataset.dec)||0, suffix=el.dataset.suffix||'', obj={val:0};
        gsap.to(obj,{val:target,duration:1.4,ease:'power2.out',onUpdate(){el.textContent=dec>0?obj.val.toFixed(dec)+suffix:Math.round(obj.val)+suffix;}});
      });
    },
    initCardSpotlight() {
      document.querySelectorAll('.spotlight-card').forEach(card => {
        card.addEventListener('mousemove', e => {
          const r=card.getBoundingClientRect();
          card.style.setProperty('--mx',((e.clientX-r.left)/r.width*100)+'%');
          card.style.setProperty('--my',((e.clientY-r.top)/r.height*100)+'%');
        });
      });
    },

    /* ── Team ────────────────────────────────────────────────── */
    async createTeam() {
      const f=this.teamForm; if(!f.name.trim()){f.error='Team name required';return;} f.loading=true;f.error='';
      try {
        const d=await this.api('/teams',{method:'POST',body:JSON.stringify({name:f.name})});
        // Backend returns { team, token } — store the fresh JWT immediately so
        // the team_id is embedded before any subsequent API calls.
        if (d.token) {
          localStorage.setItem('jwt_token', d.token);
          const p = JSON.parse(atob(d.token.split('.')[1]));
          this.user.teamId = p.team_id || '';
        }
        this.team = d.team || d;
        showToast('Team "'+(d.team?.name||d.name)+'" created');
        f.name='';
        await this.fetchData();
        this.$nextTick(()=>this.animatePage());
      }
      catch(err){f.error=err.message;} finally{f.loading=false;}
    },
    async addMember() {
      const f=this.memberForm; if(!f.email.trim()){f.error='Email required';return;} f.loading=true;f.error='';
      try { await this.api('/teams/members',{method:'POST',body:JSON.stringify({member_email:f.email})}); showToast('Member added'); f.email=''; await this.fetchData(); }
      catch(err){f.error=err.message;} finally{f.loading=false;}
    },
    async removeMember(id) {
      if(!confirm('Remove this member?'))return;
      try { await this.api('/teams/members/'+id,{method:'DELETE'}); showToast('Member removed'); await this.fetchData(); }
      catch(err){showToast(err.message,'error');}
    },

    /* ── Model ───────────────────────────────────────────────── */
    handleModelFile(e){this.modelForm.file=e.target.files[0]||null;},
    async uploadModel() {
      const f=this.modelForm; if(!f.name.trim()){f.error='Name required';return;} if(!f.file){f.error='Select .pkl';return;} f.loading=true;f.error='';
      try { const fd=new FormData(); fd.append('name',f.name);fd.append('file',f.file); const d=await this.api('/models/upload',{method:'POST',body:fd}); showToast('Uploaded — '+d.model_type); f.name='';f.file=null; document.getElementById('model-file-input').value=''; await this.fetchData(); }
      catch(err){f.error=err.message;} finally{f.loading=false;}
    },
    async saveParams() {
      const f=this.paramsForm; let params; try{params=JSON.parse(f.raw);}catch{f.error='Invalid JSON';return;} f.loading=true;f.error='';
      try { const d=await this.api('/models/parameters',{method:'PUT',body:JSON.stringify({parameters:params})}); showToast('Parameters saved'); if(d.rejected_params?.length)showToast('Rejected: '+d.rejected_params.join(', '),'error'); await this.fetchData(); }
      catch(err){f.error=err.message;} finally{f.loading=false;}
    },

    /* ── Training ─────────────────────────────────────────────── */
    handleTrainFile(e){this.trainForm.file=e.target.files[0]||null;},
    async startTraining() {
      const f=this.trainForm; if(!f.target.trim()){f.error='Target column required';return;} if(!f.file){f.error='Select CSV';return;} f.loading=true;f.error='';f.result=null;
      try { const fd=new FormData(); fd.append('target_column',f.target);fd.append('file',f.file); const d=await this.api('/training/start',{method:'POST',body:fd}); f.result=d; showToast('Round '+d.round+' complete!'); f.file=null; document.getElementById('train-file-input').value=''; await this.fetchData(); }
      catch(err){f.error=err.message;showToast(err.message,'error');} finally{f.loading=false;}
    },

    /* ── Helpers ─────────────────────────────────────────────── */
    getMemberName(id){const m=this.allMembers.find(u=>u.id===id);return m?m.name:id?id.substring(0,8)+'…':'—';},
    statusClass(s){if(s==='completed')return 'text-[#00ff9d] bg-[#00ff9d]/10 border-[#00ff9d]/20';if(s==='in_progress')return 'text-amber-400 bg-amber-400/10 border-amber-400/20';if(s==='failed')return 'text-red-400 bg-red-400/10 border-red-400/20';return 'text-slate-500 bg-slate-500/10 border-slate-500/20';},
    latestScore(){const r=this.history.find(h=>h.status==='completed');return r?.metrics?.score||0;},
    totalRows(){return this.history.filter(r=>r.status==='completed').reduce((s,r)=>s+(r.data_size||0),0);},

    /* ── Charts ──────────────────────────────────────────────── */
    updateCharts(){this.$nextTick(()=>{this.buildAccuracyChart();this.buildContribChart();});},
    buildAccuracyChart() {
      const ctx=document.getElementById('accuracyChart'); if(!ctx)return;
      const rounds=[...new Set(this.history.map(r=>r.round))].sort((a,b)=>a-b);
      const data=rounds.map(round=>{const runs=this.history.filter(r=>r.round===round&&r.status==='completed');if(!runs.length)return null;return runs.reduce((s,r)=>s+((r.metrics?.score)||0),0)/runs.length;});
      if(accuracyChart)accuracyChart.destroy();
      const g=ctx.getContext('2d').createLinearGradient(0,0,0,250);
      g.addColorStop(0,'rgba(0,229,255,0.22)');g.addColorStop(1,'rgba(0,229,255,0)');
      accuracyChart=new Chart(ctx,{type:'line',data:{labels:rounds.map(l=>'R'+l),datasets:[{label:'Score',data,borderColor:'#00e5ff',borderWidth:2,backgroundColor:g,fill:true,tension:0.4,pointBackgroundColor:'#00e5ff',pointBorderColor:'#152a54',pointBorderWidth:2,pointRadius:5,pointHoverRadius:7}]},options:{responsive:true,maintainAspectRatio:false,animation:{duration:900,easing:'easeInOutQuart'},plugins:{legend:{display:false},tooltip:{backgroundColor:'#1f3768',borderColor:'rgba(0,229,255,0.28)',borderWidth:1,titleColor:'#00e5ff',bodyColor:'#dbe9ff',padding:12,cornerRadius:10,callbacks:{label:c=>' Score: '+(c.raw*100).toFixed(1)+'%'}}},scales:{y:{beginAtZero:true,max:1,ticks:{color:'#c0d2ea',callback:v=>(v*100).toFixed(0)+'%',font:{family:'Fira Code',size:11}},grid:{color:'rgba(219,233,255,0.13)'},border:{color:'rgba(219,233,255,0.16)'}},x:{ticks:{color:'#c0d2ea',font:{family:'Fira Code',size:11}},grid:{color:'rgba(219,233,255,0.13)'},border:{color:'rgba(219,233,255,0.16)'}}}}});
    },
    buildContribChart() {
      const ctx=document.getElementById('contributionChart'); if(!ctx)return;
      const contrib=this.history.reduce((acc,run)=>{if(run.status!=='completed')return acc;const n=this.getMemberName(run.member_id);acc[n]=(acc[n]||0)+(run.data_size||0);return acc;},{});
      const labels=Object.keys(contrib),data=Object.values(contrib);
      if(contributionChart)contributionChart.destroy(); if(!labels.length)return;
      contributionChart=new Chart(ctx,{type:'doughnut',data:{labels,datasets:[{data,backgroundColor:['#00e5ff','#7b2fff','#00ff9d','#f59e0b','#ef4444','#ec4899'],borderColor:'#152a54',borderWidth:3}]},options:{responsive:true,maintainAspectRatio:false,animation:{animateRotate:true,duration:900,easing:'easeInOutQuart'},cutout:'72%',plugins:{legend:{position:'bottom',labels:{color:'#dbe9ff',font:{size:12},padding:14}},tooltip:{backgroundColor:'#1f3768',borderColor:'rgba(0,229,255,0.28)',borderWidth:1,titleColor:'#00e5ff',bodyColor:'#dbe9ff',padding:12,cornerRadius:10}}}});
    },
  };
}