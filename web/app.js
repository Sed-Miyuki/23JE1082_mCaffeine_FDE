(() => {
  const state = {
    user: null,
    allowReset: false,
    resetArmed: false,
    activeTab: "my",
    pos: [],
    searchQuery: "",
    statusFilter: "",
    currentPO: null,
    isNewDraft: false,
    deleteArmed: false,
  };

  const els = {
    topbar: document.getElementById("topbar"),
    userBadge: document.getElementById("user-badge"),
    toast: document.getElementById("global-toast"),
    toastText: document.getElementById("global-toast-text"),
    toastClose: document.getElementById("global-toast-close"),
    viewLogin: document.getElementById("view-login"),
    viewDashboard: document.getElementById("view-dashboard"),
    viewDetail: document.getElementById("view-detail"),
    loginForm: document.getElementById("login-form"),
    loginPassword: document.getElementById("login-password"),
    btnTogglePassword: document.getElementById("btn-toggle-password"),
    btnLoginSubmit: document.getElementById("btn-login-submit"),
    loginError: document.getElementById("login-error"),
    btnResetDemo: document.getElementById("btn-reset-demo"),
    btnResetDemoLabel: document.getElementById("btn-reset-demo-label"),
    dashboardKPIs: document.getElementById("dashboard-kpis"),
    dashboardTabs: document.getElementById("dashboard-tabs"),
    creatorDropzone: document.getElementById("creator-dropzone"),
    uploadBtnLabel: document.getElementById("upload-btn-label"),
    searchPOs: document.getElementById("search-pos"),
    filterStatus: document.getElementById("filter-status"),
    btnRefreshDashboard: document.getElementById("btn-refresh-dashboard"),
    btnClearFilters: document.getElementById("btn-clear-filters"),
    poTableBody: document.getElementById("po-table-body"),
    poEmptyState: document.getElementById("po-empty-state"),
    detailBadges: document.getElementById("detail-header-badges"),
    detailStepper: document.getElementById("detail-stepper"),
    detailAlerts: document.getElementById("detail-alerts"),
    detailLockNote: document.getElementById("detail-lock-note"),
    fieldPONumber: document.getElementById("field-po-number"),
    fieldPODate: document.getElementById("field-po-date"),
    fieldPODateDisplay: document.getElementById("field-po-date-display"),
    fieldVendor: document.getElementById("field-vendor-name"),
    fieldDocTotal: document.getElementById("field-doc-total"),
    btnMatchLineSum: document.getElementById("btn-match-line-sum"),
    calcTotalDisplay: document.getElementById("calc-total-display"),
    totalsMatchBadge: document.getElementById("totals-match-badge"),
    lineItemsBody: document.getElementById("line-items-body"),
    btnAddLine: document.getElementById("btn-add-line"),
    detailCreatorBar: document.getElementById("detail-creator-bar"),
    detailSelfApproveNote: document.getElementById("detail-self-approve-note"),
    btnDeleteDraft: document.getElementById("btn-delete-draft"),
    btnSaveDraft: document.getElementById("btn-save-draft"),
    btnSubmitPO: document.getElementById("btn-submit-po"),
    detailApproverBar: document.getElementById("detail-approver-bar"),
    fieldDecisionRemark: document.getElementById("field-decision-remark"),
    btnApprovePO: document.getElementById("btn-approve-po"),
    btnRejectPO: document.getElementById("btn-reject-po"),
    linkOpenPDF: document.getElementById("link-open-pdf"),
    pdfFilenameLabel: document.getElementById("pdf-filename-label"),
    pdfPreviewWrap: document.getElementById("pdf-preview-wrap"),
    pdfPreviewFrame: document.getElementById("pdf-preview-frame"),
    pdfEmptyWrap: document.getElementById("pdf-empty-wrap"),
    pdfAttachWrap: document.getElementById("pdf-attach-wrap"),
    inputAttachPDF: document.getElementById("input-attach-pdf"),
    inputUploadPDF: document.getElementById("input-upload-pdf"),
    actionHistoryList: document.getElementById("action-history-list"),
  };

  // --- Theme (Dark / Light Mode) ---
  const sunIcon = `<svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><circle cx="12" cy="12" r="5"/><line x1="12" y1="1" x2="12" y2="3"/><line x1="12" y1="21" x2="12" y2="23"/><line x1="4.22" y1="4.22" x2="5.64" y2="5.64"/><line x1="18.36" y1="18.36" x2="19.78" y2="19.78"/><line x1="1" y1="12" x2="3" y2="12"/><line x1="21" y1="12" x2="23" y2="12"/><line x1="4.22" y1="19.78" x2="5.64" y2="18.36"/><line x1="18.36" y1="5.64" x2="19.78" y2="4.22"/></svg>`;
  const moonIcon = `<svg class="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>`;

  function renderThemeButtons() {
    const isDark = document.documentElement.classList.contains("dark");
    const topBtn = document.getElementById("btn-theme-toggle");
    const loginBtn = document.getElementById("btn-login-theme-toggle");
    if (topBtn) topBtn.innerHTML = isDark ? sunIcon : moonIcon;
    if (loginBtn) {
      loginBtn.innerHTML = isDark ? `${sunIcon}<span>Light Mode</span>` : `${moonIcon}<span>Dark Mode</span>`;
    }
  }

  function toggleTheme() {
    const isDark = document.documentElement.classList.toggle("dark");
    localStorage.setItem("pep_theme", isDark ? "dark" : "light");
    renderThemeButtons();
  }

  document.querySelectorAll(".theme-toggle-btn").forEach((btn) => {
    btn.addEventListener("click", toggleTheme);
  });
  renderThemeButtons();

  // --- Helpers ---
  function escapeHTML(str) {
    return String(str ?? "")
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function formatPaiseINR(paise) {
    if (paise === null || paise === undefined) return "—";
    const rupees = paise / 100;
    return "₹" + rupees.toLocaleString("en-IN", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  }

  function paiseToInput(paise) {
    if (paise === null || paise === undefined) return "";
    return (paise / 100).toFixed(2);
  }

  function parseRupeesToPaise(raw) {
    const cleaned = String(raw ?? "")
      .replace(/₹|Rs\.?|INR|,|\s+/gi, "")
      .trim();
    if (!cleaned) return null;
    if (!/^\d+(\.\d{1,2})?$/.test(cleaned)) return NaN;
    const [whole, frac = ""] = cleaned.split(".");
    return parseInt(whole, 10) * 100 + parseInt(frac.padEnd(2, "0"), 10);
  }

  function formatDateDDMMYYYY(iso) {
    if (!iso) return "—";
    const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso);
    if (!m) return iso;
    return `${m[3]}-${m[2]}-${m[1]}`;
  }

  function formatTimestamp(ts) {
    if (!ts) return "";
    const d = new Date(ts);
    const dd = String(d.getDate()).padStart(2, "0");
    const mm = String(d.getMonth() + 1).padStart(2, "0");
    const yyyy = d.getFullYear();
    const hh = String(d.getHours()).padStart(2, "0");
    const min = String(d.getMinutes()).padStart(2, "0");
    return `${dd}-${mm}-${yyyy} ${hh}:${min}`;
  }

  function showToast(msg, kind = "info") {
    const styles = {
      info: "bg-slate-100 dark:bg-slate-800 border-slate-300 dark:border-slate-700 text-slate-800 dark:text-slate-100",
      success: "bg-emerald-50 dark:bg-emerald-950/60 border-emerald-200 dark:border-emerald-800 text-emerald-800 dark:text-emerald-200",
      error: "bg-rose-50 dark:bg-rose-950/60 border-rose-200 dark:border-rose-800 text-rose-800 dark:text-rose-200",
    };
    els.toast.className = `mb-4 p-3.5 rounded-xl border text-sm font-medium shadow-sm flex items-center justify-between gap-3 ${styles[kind] || styles.info}`;
    els.toastText.textContent = msg;
    els.toast.classList.remove("hidden");
    clearTimeout(showToast._t);
    showToast._t = setTimeout(() => els.toast.classList.add("hidden"), 6000);
  }

  async function apiFetch(url, options = {}, retried = false) {
    const resp = await fetch(url, { credentials: "same-origin", ...options });
    if (resp.status === 401 && !retried && !url.startsWith("/api/auth/")) {
      const refResp = await fetch("/api/auth/refresh", { method: "POST", credentials: "same-origin" });
      if (refResp.ok) {
        return apiFetch(url, options, true);
      }
      setLoggedOut();
      throw new Error("Session expired. Please sign in again.");
    }
    const contentType = resp.headers.get("content-type") || "";
    const data = contentType.includes("application/json") ? await resp.json() : null;
    if (!resp.ok) {
      const err = new Error(data?.error || `Request failed (${resp.status})`);
      err.status = resp.status;
      err.issues = data?.issues || [];
      throw err;
    }
    return data;
  }

  function statusBadgeHTML(status) {
    const map = {
      DRAFT: "bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300 border-slate-300 dark:border-slate-700",
      SUBMITTED: "bg-amber-50 dark:bg-amber-950/60 text-amber-800 dark:text-amber-300 border-amber-300 dark:border-amber-800",
      APPROVED: "bg-emerald-50 dark:bg-emerald-950/60 text-emerald-800 dark:text-emerald-300 border-emerald-300 dark:border-emerald-800",
      REJECTED: "bg-rose-50 dark:bg-rose-950/60 text-rose-800 dark:text-rose-300 border-rose-300 dark:border-rose-800",
    };
    const cls = map[status] || map.DRAFT;
    return `<span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-[11px] font-semibold border ${cls}">${escapeHTML(status)}</span>`;
  }

  function mathBadgeHTML(po) {
    if (po.calculated_total_paise === null || po.calculated_total_paise === undefined) {
      return `<span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-medium bg-amber-50 dark:bg-amber-950/50 text-amber-800 dark:text-amber-300 border border-amber-200 dark:border-amber-800">No lines</span>`;
    }
    if (po.totals_match) {
      return `<span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-emerald-50 dark:bg-emerald-950/50 text-emerald-700 dark:text-emerald-300 border border-emerald-200 dark:border-emerald-800">Matched ✓</span>`;
    }
    return `<span class="inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-semibold bg-rose-50 dark:bg-rose-950/50 text-rose-700 dark:text-rose-300 border border-rose-200 dark:border-rose-800">Mismatch !</span>`;
  }

  function setLoggedOut() {
    state.user = null;
    state.allowReset = false;
    state.resetArmed = false;
    state.currentPO = null;
    els.topbar.classList.add("hidden");
    els.viewDashboard.classList.add("hidden");
    els.viewDetail.classList.add("hidden");
    els.viewLogin.classList.remove("hidden");
  }

  function setLoggedIn(user, allowReset = false) {
    state.user = user;
    state.allowReset = Boolean(allowReset);
    state.resetArmed = false;

    const rolePills = [];
    if (user.is_creator) rolePills.push(`<span class="px-2 py-0.5 rounded-full bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300 border border-slate-200 dark:border-slate-700 text-[10px] font-semibold">Creator</span>`);
    if (user.is_approver) rolePills.push(`<span class="px-2 py-0.5 rounded-full bg-amber-50 dark:bg-amber-950/60 text-amber-800 dark:text-amber-300 border border-amber-200 dark:border-amber-800 text-[10px] font-semibold">Approver</span>`);
    els.userBadge.innerHTML = `
      <div class="text-xs font-bold text-slate-900 dark:text-white">${escapeHTML(user.username)}</div>
      <div class="flex items-center justify-end gap-1 mt-0.5">${rolePills.join("")}</div>
    `;

    const showReset = Boolean(state.allowReset && user.is_approver);
    els.btnResetDemo.classList.toggle("hidden", !showReset);
    els.btnResetDemoLabel.textContent = "Reset All POs";

    els.topbar.classList.remove("hidden");
    els.viewLogin.classList.add("hidden");
    state.activeTab = user.is_creator ? "my" : "queue";
    renderDashboard();
  }

  async function init() {
    try {
      const data = await apiFetch("/api/auth/me");
      setLoggedIn(data.user, data.allow_reset);
    } catch {
      setLoggedOut();
    }
  }

  async function renderDashboard() {
    els.viewDetail.classList.add("hidden");
    els.viewDashboard.classList.remove("hidden");

    const tabs = [];
    if (state.user.is_creator) tabs.push({ id: "my", label: "My POs" });
    if (state.user.is_approver) tabs.push({ id: "queue", label: "Approval Queue" });
    if (state.user.is_approver) tabs.push({ id: "all", label: "All Visible" });

    els.dashboardTabs.innerHTML = tabs
      .map((t) => {
        const active = state.activeTab === t.id;
        return `<button data-tab="${t.id}" class="tab-btn px-3.5 py-1.5 text-xs font-semibold rounded-lg transition ${
          active
            ? "bg-white dark:bg-slate-900 text-slate-900 dark:text-white shadow-sm"
            : "text-slate-600 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white"
        }">${escapeHTML(t.label)}</button>`;
      })
      .join("");

    els.dashboardTabs.querySelectorAll(".tab-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.activeTab = btn.dataset.tab;
        renderDashboard();
      });
    });

    els.creatorDropzone.classList.toggle("hidden", !state.user.is_creator);

    const scope = state.activeTab === "all" ? "" : state.activeTab;
    try {
      const data = await apiFetch(`/api/pos${scope ? `?scope=${encodeURIComponent(scope)}` : ""}`);
      state.pos = data.purchase_orders || [];
      renderKPIs();
      renderPOTable();
    } catch (err) {
      showToast(err.message, "error");
    }
  }

  function renderKPIs() {
    const total = state.pos.length;
    const actionNeeded = state.pos.filter((p) => p.status === "DRAFT" || p.status === "REJECTED").length;
    const pending = state.pos.filter((p) => p.status === "SUBMITTED").length;
    const approvedSum = state.pos
      .filter((p) => p.status === "APPROVED" && p.document_total_paise)
      .reduce((acc, p) => acc + p.document_total_paise, 0);

    const cards = [
      { label: "Visible POs", value: String(total), sub: "In current view", tone: "text-slate-900 dark:text-white" },
      { label: "Draft / Rejected", value: String(actionNeeded), sub: "Editable by creator", tone: "text-rose-700 dark:text-rose-400" },
      { label: "Awaiting Decision", value: String(pending), sub: "In approval queue", tone: "text-amber-700 dark:text-amber-400" },
      { label: "Approved Value", value: formatPaiseINR(approvedSum), sub: "Locked & verified", tone: "text-emerald-700 dark:text-emerald-400" },
    ];

    els.dashboardKPIs.innerHTML = cards
      .map(
        (c) => `
      <div class="bg-white dark:bg-slate-900 rounded-2xl border border-slate-200 dark:border-slate-800 shadow-sm p-4">
        <div class="text-[11px] font-semibold uppercase tracking-wide text-slate-500 dark:text-slate-400">${escapeHTML(c.label)}</div>
        <div class="text-xl font-bold mt-1 ${c.tone} font-mono">${escapeHTML(c.value)}</div>
        <div class="text-[11px] text-slate-400 dark:text-slate-500 mt-0.5">${escapeHTML(c.sub)}</div>
      </div>`
      )
      .join("");
  }

  function renderPOTable() {
    const q = state.searchQuery.trim().toLowerCase();
    const st = state.statusFilter;
    const hasFilter = Boolean(q || st);
    els.btnClearFilters.classList.toggle("hidden", !hasFilter);

    const filtered = state.pos.filter((po) => {
      if (st && po.status !== st) return false;
      if (!q) return true;
      const hay = [po.po_number, po.vendor_name, po.created_by_username, po.pdf_filename]
        .filter(Boolean)
        .join(" ")
        .toLowerCase();
      return hay.includes(q);
    });

    if (filtered.length === 0) {
      els.poTableBody.innerHTML = "";
      els.poEmptyState.classList.remove("hidden");
      return;
    }
    els.poEmptyState.classList.add("hidden");
    els.poTableBody.innerHTML = filtered
      .map((po) => {
        const ownNote =
          state.user.is_approver && po.created_by === state.user.id && po.status === "SUBMITTED"
            ? `<span class="block text-[10px] text-amber-700 dark:text-amber-400 font-medium">Own PO (locked from self-approve)</span>`
            : "";
        return `
        <tr class="hover:bg-slate-50/80 dark:hover:bg-slate-800/50 transition cursor-pointer po-row" data-open-id="${escapeHTML(po.id)}">
          <td class="px-4 py-3 font-semibold text-slate-900 dark:text-white">${escapeHTML(po.po_number || "(Draft — unset)")}</td>
          <td class="px-4 py-3 text-slate-600 dark:text-slate-300 font-mono text-xs">${escapeHTML(formatDateDDMMYYYY(po.po_date))}</td>
          <td class="px-4 py-3 text-slate-700 dark:text-slate-200">${escapeHTML(po.vendor_name || "—")}</td>
          <td class="px-4 py-3 text-slate-600 dark:text-slate-300">${escapeHTML(po.created_by_username || po.created_by)}${ownNote}</td>
          <td class="px-4 py-3 text-right font-mono font-semibold text-slate-900 dark:text-white">${escapeHTML(formatPaiseINR(po.document_total_paise))}</td>
          <td class="px-4 py-3">${mathBadgeHTML(po)}</td>
          <td class="px-4 py-3"><span class="px-2 py-0.5 text-[11px] font-medium rounded-md bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300">${escapeHTML(po.extraction_method)}</span></td>
          <td class="px-4 py-3">${statusBadgeHTML(po.status)}</td>
          <td class="px-4 py-3 text-right">
            <button data-open-id="${escapeHTML(po.id)}" class="open-po-btn px-3 py-1 text-xs font-semibold rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 text-slate-700 dark:text-slate-200 hover:bg-slate-900 hover:text-white dark:hover:bg-amber-600 transition">Review</button>
          </td>
        </tr>`;
      })
      .join("");

    els.poTableBody.querySelectorAll(".po-row").forEach((row) => {
      row.addEventListener("click", () => openPODetail(row.dataset.openId));
    });
  }

  async function openPODetail(poID) {
    try {
      const data = await apiFetch(`/api/pos/${encodeURIComponent(poID)}`);
      state.isNewDraft = false;
      state.deleteArmed = false;
      state.currentPO = data.purchase_order;
      renderDetailView();
    } catch (err) {
      showToast(err.message, "error");
    }
  }

  function openNewManualDraft() {
    state.isNewDraft = true;
    state.deleteArmed = false;
    state.currentPO = {
      id: null,
      po_number: "",
      po_date: "",
      vendor_name: "",
      document_total_paise: null,
      calculated_total_paise: null,
      totals_match: false,
      status: "DRAFT",
      extraction_method: "manual",
      pdf_filename: "manual-entry",
      pdf_storage_key: "manual-entry",
      line_items: [],
      action_history: [],
      validation_errors: [],
      validation_warnings: [{ field: "line_items", message: "Line items not checked" }],
      can_edit: true,
      can_submit: true,
      can_approve: false,
      can_reject: false,
    };
    renderDetailView();
  }

  function renderStepper(status) {
    const steps =
      status === "REJECTED"
        ? [
            { id: "DRAFT", label: "Draft Created" },
            { id: "SUBMITTED", label: "Submitted" },
            { id: "REJECTED", label: "Rejected (Creator Fixes)" },
            { id: "APPROVED", label: "Approved" },
          ]
        : [
            { id: "DRAFT", label: "1. Draft & Checks" },
            { id: "SUBMITTED", label: "2. Finance Review" },
            { id: "APPROVED", label: "3. Approved (Final)" },
          ];
    const order = steps.map((s) => s.id);
    const activeIdx = Math.max(0, order.indexOf(status));

    els.detailStepper.innerHTML = `
      <div class="flex flex-wrap items-center gap-3 sm:gap-6">
        ${steps
          .map((step, i) => {
            const done = i < activeIdx || (status === "APPROVED" && step.id === "APPROVED");
            const current = i === activeIdx;
            let badgeCls = "bg-slate-100 dark:bg-slate-800 text-slate-500 dark:text-slate-400 border-slate-200 dark:border-slate-700";
            if (current && status === "REJECTED") badgeCls = "bg-rose-600 text-white border-rose-600";
            else if (done || current) badgeCls = "bg-slate-900 dark:bg-amber-600 text-white border-slate-900 dark:border-amber-600";
            return `
              <div class="flex items-center gap-2 text-xs">
                <span class="w-5 h-5 rounded-full border flex items-center justify-center font-bold text-[10px] ${badgeCls}">${done && !current ? "✓" : i + 1}</span>
                <span class="${current ? "font-bold text-slate-900 dark:text-white" : "font-medium text-slate-500 dark:text-slate-400"}">${escapeHTML(step.label)}</span>
              </div>
              ${i < steps.length - 1 ? `<span class="hidden sm:inline text-slate-300 dark:text-slate-700">&rarr;</span>` : ""}
            `;
          })
          .join("")}
      </div>
    `;
  }

  function renderDetailView(overrideIssues = null) {
    const po = state.currentPO;
    els.viewDashboard.classList.add("hidden");
    els.viewDetail.classList.remove("hidden");

    const canEdit = po.can_edit;
    renderStepper(po.status);

    els.detailBadges.innerHTML = `
      ${statusBadgeHTML(po.status)}
      <span class="px-2.5 py-0.5 text-xs font-medium rounded-full bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300 border border-slate-200 dark:border-slate-700">Source: ${escapeHTML(po.extraction_method)}</span>
    `;
    els.detailLockNote.textContent = canEdit ? "Editable (Draft / Rejected)" : "Read-only (Locked)";

    els.fieldPONumber.value = po.po_number || "";
    els.fieldPODate.value = po.po_date || "";
    els.fieldPODateDisplay.textContent = po.po_date ? `(${formatDateDDMMYYYY(po.po_date)})` : "";
    els.fieldVendor.value = po.vendor_name || "";
    els.fieldDocTotal.value = paiseToInput(po.document_total_paise);

    [els.fieldPONumber, els.fieldPODate, els.fieldVendor, els.fieldDocTotal].forEach((el) => {
      el.disabled = !canEdit;
      el.classList.remove("field-error");
    });
    els.btnAddLine.classList.toggle("hidden", !canEdit);

    renderLineItems(po.line_items || [], canEdit);
    updateTotalsPreview();

    const issues = overrideIssues || po.validation_errors || [];
    const warnings = po.validation_warnings || [];
    renderAlerts(issues, warnings, po.extraction_warning);
    highlightErrorFields(issues);

    els.detailCreatorBar.classList.toggle("hidden", !canEdit);
    els.btnSubmitPO.textContent = po.status === "REJECTED" ? "Resubmit for Approval" : "Submit for Approval";
    els.btnSubmitPO.classList.toggle("hidden", state.isNewDraft);

    const canDeleteDraft = Boolean(!state.isNewDraft && canEdit && po.status === "DRAFT");
    els.btnDeleteDraft.classList.toggle("hidden", !canDeleteDraft);
    els.btnDeleteDraft.textContent = state.deleteArmed ? "Click again to confirm delete" : "Delete Draft";

    const showSelfApproveNote = Boolean(
      state.user?.is_approver && po.created_by === state.user.id && po.status === "SUBMITTED"
    );
    els.detailSelfApproveNote.classList.toggle("hidden", !showSelfApproveNote);

    const showApproverBar = Boolean(po.can_approve || po.can_reject);
    els.detailApproverBar.classList.toggle("hidden", !showApproverBar);
    els.fieldDecisionRemark.value = "";

    els.pdfFilenameLabel.textContent =
      po.pdf_filename && po.pdf_filename !== "manual-entry" ? `File: ${po.pdf_filename}` : "Manual entry (no PDF attached yet)";
    if (po.pdf_signed_url) {
      els.linkOpenPDF.href = po.pdf_signed_url;
      els.linkOpenPDF.classList.remove("hidden");
      els.pdfPreviewFrame.src = po.pdf_signed_url;
      els.pdfPreviewWrap.classList.remove("hidden");
      els.pdfEmptyWrap.classList.add("hidden");
    } else {
      els.linkOpenPDF.classList.add("hidden");
      els.pdfPreviewFrame.src = "about:blank";
      els.pdfPreviewWrap.classList.add("hidden");
      els.pdfEmptyWrap.classList.remove("hidden");
    }
    els.pdfAttachWrap.classList.toggle("hidden", !canEdit || state.isNewDraft);

    const hist = po.action_history || [];
    if (hist.length === 0) {
      els.actionHistoryList.innerHTML = `<li class="text-slate-400 dark:text-slate-500">No recorded actions yet. Save draft to initialize audit log.</li>`;
    } else {
      els.actionHistoryList.innerHTML = hist
        .map((h) => {
          const remarkHTML = h.remark
            ? `<div class="mt-1.5 p-2 rounded-lg bg-slate-50 dark:bg-slate-800 border border-slate-200 dark:border-slate-700 text-slate-700 dark:text-slate-200">${escapeHTML(h.remark)}</div>`
            : "";
          const trans = h.from_status ? `${escapeHTML(h.from_status)} → ${escapeHTML(h.to_status)}` : escapeHTML(h.to_status);
          return `
          <li class="relative border-l-2 border-slate-300 dark:border-slate-700 pl-3.5 py-0.5">
            <div class="flex items-center justify-between gap-2">
              <span class="font-bold text-slate-900 dark:text-white">${escapeHTML(h.action)} <span class="font-normal text-slate-500 dark:text-slate-400">by ${escapeHTML(h.actor_username)}</span></span>
              <span class="text-[11px] font-mono text-slate-400 dark:text-slate-500">${escapeHTML(formatTimestamp(h.created_at))}</span>
            </div>
            <div class="text-[11px] text-slate-500 dark:text-slate-400 mt-0.5">${trans}</div>
            ${remarkHTML}
          </li>`;
        })
        .join("");
    }
  }

  function renderAlerts(errors, warnings, extractionWarning) {
    const parts = [];
    if (extractionWarning && !warnings.some((w) => w.message === extractionWarning)) {
      parts.push(`<div class="p-3.5 rounded-xl bg-amber-50 dark:bg-amber-950/50 border border-amber-200 dark:border-amber-800 text-amber-900 dark:text-amber-200 text-xs font-medium">${escapeHTML(extractionWarning)}</div>`);
    }
    for (const w of warnings) {
      parts.push(`<div class="p-3.5 rounded-xl bg-amber-50 dark:bg-amber-950/50 border border-amber-200 dark:border-amber-800 text-amber-900 dark:text-amber-200 text-xs font-medium">${escapeHTML(w.message)}</div>`);
    }
    if (errors.length > 0) {
      const items = errors.map((e) => `<li>${escapeHTML(e.message)}</li>`).join("");
      parts.push(`<div class="p-3.5 rounded-xl bg-rose-50 dark:bg-rose-950/50 border border-rose-200 dark:border-rose-800 text-rose-900 dark:text-rose-200 text-xs"><p class="font-bold mb-1">Action blocked — fix the following:</p><ul class="list-disc pl-4 space-y-0.5">${items}</ul></div>`);
    }
    els.detailAlerts.innerHTML = parts.join("");
  }

  function highlightErrorFields(issues) {
    const fieldMap = {
      po_number: els.fieldPONumber,
      po_date: els.fieldPODate,
      vendor_name: els.fieldVendor,
      document_total_paise: els.fieldDocTotal,
    };
    for (const issue of issues) {
      if (fieldMap[issue.field]) {
        fieldMap[issue.field].classList.add("field-error");
      }
      const m = /^line_items\[(\d+)\]\.(.+)$/.exec(issue.field);
      if (m) {
        const input = els.lineItemsBody.querySelector(`[data-idx="${m[1]}"][data-col="${m[2]}"]`);
        if (input) input.classList.add("field-error");
      }
    }
  }

  function rowMathBadge(item, idx, canEdit) {
    const expected = Math.round((Number(item.quantity) || 0) * (Number(item.unit_price_paise) || 0));
    const ok = item.quantity > 0 && item.unit_price_paise > 0 && Math.abs(expected - (Number(item.line_total_paise) || 0)) <= 100;
    if (ok) {
      return `<span class="inline-flex items-center justify-center w-5 h-5 rounded-full bg-emerald-100 dark:bg-emerald-950 text-emerald-700 dark:text-emerald-300 font-bold" title="Qty × Unit Price matches">✓</span>`;
    }
    if (canEdit && item.quantity > 0 && item.unit_price_paise > 0) {
      return `<button type="button" data-fix-idx="${idx}" class="fix-li-btn px-1.5 py-0.5 rounded bg-rose-100 dark:bg-rose-950 text-rose-700 dark:text-rose-300 text-[10px] font-bold hover:bg-rose-200 dark:hover:bg-rose-900" title="Set to ${escapeHTML(formatPaiseINR(expected))}">Fix</button>`;
    }
    return `<span class="inline-flex items-center justify-center w-5 h-5 rounded-full bg-rose-100 dark:bg-rose-950 text-rose-700 dark:text-rose-300 font-bold" title="Expected ${escapeHTML(formatPaiseINR(expected))}">!</span>`;
  }

  function renderLineItems(items, canEdit) {
    if (items.length === 0) {
      els.lineItemsBody.innerHTML = `<tr><td colspan="7" class="px-2 py-5 text-center text-slate-400 dark:text-slate-500">No line items. Click "+ Add Row" to add items.</td></tr>`;
      return;
    }
    els.lineItemsBody.innerHTML = items
      .map((item, idx) => {
        const dis = canEdit ? "" : "disabled";
        return `
        <tr>
          <td class="px-1.5 py-1.5"><input data-idx="${idx}" data-col="sku" type="text" value="${escapeHTML(item.sku)}" ${dis} class="po-input li-input w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 text-slate-900 dark:text-slate-100 px-2 py-1" /></td>
          <td class="px-1.5 py-1.5"><input data-idx="${idx}" data-col="description" type="text" value="${escapeHTML(item.description)}" ${dis} class="po-input li-input w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 text-slate-900 dark:text-slate-100 px-2 py-1" /></td>
          <td class="px-1.5 py-1.5"><input data-idx="${idx}" data-col="quantity" type="number" step="any" value="${escapeHTML(item.quantity)}" ${dis} class="po-input li-input w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 text-slate-900 dark:text-slate-100 px-2 py-1 text-right font-mono" /></td>
          <td class="px-1.5 py-1.5"><input data-idx="${idx}" data-col="unit_price_paise" type="text" value="${escapeHTML(paiseToInput(item.unit_price_paise))}" ${dis} class="po-input li-input w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 text-slate-900 dark:text-slate-100 px-2 py-1 text-right font-mono" /></td>
          <td class="px-1.5 py-1.5"><input data-idx="${idx}" data-col="line_total_paise" type="text" value="${escapeHTML(paiseToInput(item.line_total_paise))}" ${dis} class="po-input li-input w-full rounded-lg border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-800 text-slate-900 dark:text-slate-100 px-2 py-1 text-right font-mono" /></td>
          <td class="px-1.5 py-1.5 text-center" data-check-idx="${idx}">${rowMathBadge(item, idx, canEdit)}</td>
          <td class="px-1.5 py-1.5 text-center">${canEdit ? `<button data-remove-idx="${idx}" type="button" class="remove-li-btn text-rose-600 dark:text-rose-400 hover:text-rose-800 font-bold text-base">&times;</button>` : ""}</td>
        </tr>`;
      })
      .join("");

    els.lineItemsBody.querySelectorAll(".li-input").forEach((inp) => {
      inp.addEventListener("input", () => {
        syncLineItemsFromDOM();
        const idx = Number(inp.dataset.idx);
        const cell = els.lineItemsBody.querySelector(`[data-check-idx="${idx}"]`);
        if (cell && state.currentPO.line_items[idx]) {
          cell.innerHTML = rowMathBadge(state.currentPO.line_items[idx], idx, canEdit);
          bindRowFixButtons();
        }
        updateTotalsPreview();
      });
    });
    els.lineItemsBody.querySelectorAll(".remove-li-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        syncLineItemsFromDOM();
        state.currentPO.line_items.splice(Number(btn.dataset.removeIdx), 1);
        renderLineItems(state.currentPO.line_items, true);
        updateTotalsPreview();
      });
    });
    bindRowFixButtons();
  }

  function bindRowFixButtons() {
    els.lineItemsBody.querySelectorAll(".fix-li-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        syncLineItemsFromDOM();
        const idx = Number(btn.dataset.fixIdx);
        const item = state.currentPO.line_items[idx];
        if (!item) return;
        item.line_total_paise = Math.round((Number(item.quantity) || 0) * (Number(item.unit_price_paise) || 0));
        renderLineItems(state.currentPO.line_items, true);
        updateTotalsPreview();
      });
    });
  }

  function syncLineItemsFromDOM() {
    const rows = new Map();
    els.lineItemsBody.querySelectorAll(".li-input").forEach((inp) => {
      const idx = Number(inp.dataset.idx);
      const col = inp.dataset.col;
      if (!rows.has(idx)) rows.set(idx, {});
      const row = rows.get(idx);
      if (col === "quantity") {
        row.quantity = parseFloat(inp.value) || 0;
      } else if (col === "unit_price_paise" || col === "line_total_paise") {
        const p = parseRupeesToPaise(inp.value);
        row[col] = Number.isNaN(p) || p === null ? 0 : p;
      } else {
        row[col] = inp.value;
      }
    });
    state.currentPO.line_items = Array.from(rows.keys())
      .sort((a, b) => a - b)
      .map((k) => rows.get(k));
  }

  function updateTotalsPreview() {
    const items = state.currentPO?.line_items || [];
    const docPaise = parseRupeesToPaise(els.fieldDocTotal.value);
    const canEdit = Boolean(state.currentPO?.can_edit);

    if (items.length === 0) {
      els.calcTotalDisplay.textContent = "—";
      els.btnMatchLineSum.classList.add("hidden");
      els.totalsMatchBadge.innerHTML = `<span class="px-2 py-0.5 rounded-full bg-amber-50 dark:bg-amber-950/60 text-amber-800 dark:text-amber-300 border border-amber-200 dark:border-amber-800 font-semibold">Line items not checked</span>`;
      return;
    }
    const calcSum = items.reduce((acc, it) => acc + (Number(it.line_total_paise) || 0), 0);
    els.calcTotalDisplay.textContent = formatPaiseINR(calcSum);
    const matches = docPaise !== null && !Number.isNaN(docPaise) && Math.abs(calcSum - docPaise) <= 100;
    els.btnMatchLineSum.classList.toggle("hidden", !canEdit || matches);

    if (matches) {
      els.totalsMatchBadge.innerHTML = `<span class="px-2 py-0.5 rounded-full bg-emerald-50 dark:bg-emerald-950/60 text-emerald-700 dark:text-emerald-300 border border-emerald-200 dark:border-emerald-800 font-semibold">Totals Match ✓</span>`;
    } else {
      els.totalsMatchBadge.innerHTML = `<span class="px-2 py-0.5 rounded-full bg-rose-50 dark:bg-rose-950/60 text-rose-700 dark:text-rose-300 border border-rose-200 dark:border-rose-800 font-semibold">Totals Mismatch !</span>`;
    }
  }

  function collectFormPayload() {
    syncLineItemsFromDOM();
    const docPaise = parseRupeesToPaise(els.fieldDocTotal.value);
    if (Number.isNaN(docPaise)) {
      throw new Error("Document total must be a valid number (up to 2 decimals)");
    }
    return {
      po_number: els.fieldPONumber.value.trim() || null,
      po_date: els.fieldPODate.value.trim() || null,
      vendor_name: els.fieldVendor.value.trim() || null,
      document_total_paise: docPaise,
      extraction_method: state.currentPO.extraction_method || "manual",
      line_items: state.currentPO.line_items || [],
    };
  }

  async function saveCurrentPO() {
    const payload = collectFormPayload();
    if (state.isNewDraft) {
      const data = await apiFetch("/api/pos", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      state.isNewDraft = false;
      state.currentPO = data.purchase_order;
    } else {
      const data = await apiFetch(`/api/pos/${encodeURIComponent(state.currentPO.id)}`, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      state.currentPO = data.purchase_order;
    }
    renderDetailView();
    showToast("Draft saved.", "success");
  }

  async function uploadPDFFile(file) {
    if (!file) return;
    els.uploadBtnLabel.textContent = "Reading PDF...";
    const fd = new FormData();
    fd.append("file", file);
    try {
      const data = await apiFetch("/api/pos/upload", { method: "POST", body: fd });
      state.isNewDraft = false;
      state.deleteArmed = false;
      state.currentPO = data.purchase_order;
      renderDetailView();
      if (state.currentPO.extraction_method === "manual") {
        showToast("PDF could not be read automatically — enter details manually beside the preview.", "info");
      } else {
        showToast("PDF extracted into Draft PO. Please review before submitting.", "success");
      }
    } catch (err) {
      showToast(err.message, "error");
    } finally {
      els.uploadBtnLabel.textContent = "Upload PO PDF";
    }
  }

  // Event bindings
  els.toastClose.addEventListener("click", () => els.toast.classList.add("hidden"));

  els.btnTogglePassword.addEventListener("click", () => {
    const isPwd = els.loginPassword.type === "password";
    els.loginPassword.type = isPwd ? "text" : "password";
    els.btnTogglePassword.textContent = isPwd ? "Hide" : "Show";
  });

  els.loginForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    els.loginError.classList.add("hidden");
    els.btnLoginSubmit.disabled = true;
    els.btnLoginSubmit.textContent = "Signing in...";
    try {
      const data = await apiFetch("/api/auth/login", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          login: document.getElementById("login-username").value,
          password: els.loginPassword.value,
        }),
      });
      els.loginForm.reset();
      setLoggedIn(data.user, data.allow_reset);
    } catch (err) {
      els.loginError.textContent = err.message;
      els.loginError.classList.remove("hidden");
    } finally {
      els.btnLoginSubmit.disabled = false;
      els.btnLoginSubmit.textContent = "Sign in to Portal";
    }
  });

  els.btnResetDemo.addEventListener("click", async () => {
    if (!state.resetArmed) {
      state.resetArmed = true;
      els.btnResetDemoLabel.textContent = "Confirm Wipe All POs?";
      clearTimeout(els.btnResetDemo._t);
      els.btnResetDemo._t = setTimeout(() => {
        state.resetArmed = false;
        els.btnResetDemoLabel.textContent = "Reset All POs";
      }, 5000);
      return;
    }
    els.btnResetDemo.disabled = true;
    els.btnResetDemoLabel.textContent = "Resetting...";
    try {
      const res = await apiFetch("/api/admin/reset", { method: "POST" });
      state.resetArmed = false;
      els.btnResetDemoLabel.textContent = "Reset All POs";
      showToast(`Reset complete (${res.deleted_files || 0} PDFs removed).`, "success");
      renderDashboard();
    } catch (err) {
      state.resetArmed = false;
      els.btnResetDemoLabel.textContent = "Reset All POs";
      showToast(err.message, "error");
    } finally {
      els.btnResetDemo.disabled = false;
    }
  });

  document.getElementById("btn-logout").addEventListener("click", async () => {
    try { await apiFetch("/api/auth/logout", { method: "POST" }); } catch {}
    setLoggedOut();
  });

  document.getElementById("btn-logout-all").addEventListener("click", async () => {
    try { await apiFetch("/api/auth/logout-all", { method: "POST" }); } catch {}
    setLoggedOut();
    showToast("All sessions revoked.", "info");
  });

  els.searchPOs.addEventListener("input", () => {
    state.searchQuery = els.searchPOs.value;
    renderPOTable();
  });
  els.filterStatus.addEventListener("change", () => {
    state.statusFilter = els.filterStatus.value;
    renderPOTable();
  });
  els.btnRefreshDashboard.addEventListener("click", renderDashboard);
  els.btnClearFilters.addEventListener("click", () => {
    state.searchQuery = "";
    state.statusFilter = "";
    els.searchPOs.value = "";
    els.filterStatus.value = "";
    renderPOTable();
  });

  document.getElementById("btn-new-manual-po").addEventListener("click", openNewManualDraft);
  document.getElementById("btn-back-dashboard").addEventListener("click", renderDashboard);

  els.fieldDocTotal.addEventListener("input", updateTotalsPreview);
  els.fieldPODate.addEventListener("change", () => {
    els.fieldPODateDisplay.textContent = els.fieldPODate.value ? `(${formatDateDDMMYYYY(els.fieldPODate.value)})` : "";
  });

  els.btnMatchLineSum.addEventListener("click", () => {
    syncLineItemsFromDOM();
    const calcSum = (state.currentPO?.line_items || []).reduce((acc, it) => acc + (Number(it.line_total_paise) || 0), 0);
    els.fieldDocTotal.value = paiseToInput(calcSum);
    updateTotalsPreview();
  });

  els.btnAddLine.addEventListener("click", () => {
    syncLineItemsFromDOM();
    state.currentPO.line_items.push({ sku: "", description: "", quantity: 1, unit_price_paise: 0, line_total_paise: 0 });
    renderLineItems(state.currentPO.line_items, true);
  });

  els.btnDeleteDraft.addEventListener("click", async () => {
    if (!state.currentPO?.id) return;
    if (!state.deleteArmed) {
      state.deleteArmed = true;
      els.btnDeleteDraft.textContent = "Click again to confirm delete";
      return;
    }
    try {
      await apiFetch(`/api/pos/${encodeURIComponent(state.currentPO.id)}`, { method: "DELETE" });
      showToast("Draft PO deleted.", "info");
      renderDashboard();
    } catch (err) {
      state.deleteArmed = false;
      els.btnDeleteDraft.textContent = "Delete Draft";
      showToast(err.message, "error");
    }
  });

  els.btnSaveDraft.addEventListener("click", async () => {
    try {
      await saveCurrentPO();
    } catch (err) {
      showToast(err.message, "error");
      if (err.issues?.length) renderDetailView(err.issues);
    }
  });

  els.btnSubmitPO.addEventListener("click", async () => {
    try {
      await saveCurrentPO();
      const data = await apiFetch(`/api/pos/${encodeURIComponent(state.currentPO.id)}/submit`, { method: "POST" });
      state.currentPO = data.purchase_order;
      renderDetailView();
      showToast("Purchase Order submitted for approval.", "success");
    } catch (err) {
      showToast(err.message, "error");
      if (err.issues?.length) renderDetailView(err.issues);
    }
  });

  els.btnApprovePO.addEventListener("click", async () => {
    try {
      const data = await apiFetch(`/api/pos/${encodeURIComponent(state.currentPO.id)}/approve`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ remark: els.fieldDecisionRemark.value.trim() }),
      });
      state.currentPO = data.purchase_order;
      renderDetailView();
      showToast("Purchase Order approved.", "success");
    } catch (err) {
      showToast(err.message, "error");
    }
  });

  els.btnRejectPO.addEventListener("click", async () => {
    const reason = els.fieldDecisionRemark.value.trim();
    if (!reason) {
      showToast("Rejection reason is required.", "error");
      els.fieldDecisionRemark.focus();
      return;
    }
    try {
      const data = await apiFetch(`/api/pos/${encodeURIComponent(state.currentPO.id)}/reject`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ reason }),
      });
      state.currentPO = data.purchase_order;
      renderDetailView();
      showToast("Purchase Order rejected.", "info");
    } catch (err) {
      showToast(err.message, "error");
    }
  });

  els.inputAttachPDF.addEventListener("change", async (e) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file || !state.currentPO?.id) return;
    const fd = new FormData();
    fd.append("file", file);
    try {
      const data = await apiFetch(`/api/pos/${encodeURIComponent(state.currentPO.id)}/pdf`, {
        method: "POST",
        body: fd,
      });
      state.currentPO = data.purchase_order;
      renderDetailView();
      showToast("PDF attached and stored safely.", "success");
    } catch (err) {
      showToast(err.message, "error");
    }
  });

  els.inputUploadPDF.addEventListener("change", async (e) => {
    const file = e.target.files?.[0];
    e.target.value = "";
    await uploadPDFFile(file);
  });

  els.creatorDropzone.addEventListener("dragover", (e) => {
    e.preventDefault();
    els.creatorDropzone.classList.add("dropzone-active");
  });
  els.creatorDropzone.addEventListener("dragleave", () => {
    els.creatorDropzone.classList.remove("dropzone-active");
  });
  els.creatorDropzone.addEventListener("drop", async (e) => {
    e.preventDefault();
    els.creatorDropzone.classList.remove("dropzone-active");
    const file = e.dataTransfer?.files?.[0];
    await uploadPDFFile(file);
  });

  init();
})();
