(() => {
  const state = {
    user: null,
    activeTab: "my",
    pos: [],
    currentPO: null,
    isNewDraft: false,
  };

  const els = {
    topbar: document.getElementById("topbar"),
    userBadge: document.getElementById("user-badge"),
    toast: document.getElementById("global-toast"),
    viewLogin: document.getElementById("view-login"),
    viewDashboard: document.getElementById("view-dashboard"),
    viewDetail: document.getElementById("view-detail"),
    loginForm: document.getElementById("login-form"),
    loginError: document.getElementById("login-error"),
    dashboardTabs: document.getElementById("dashboard-tabs"),
    creatorActions: document.getElementById("creator-actions"),
    poTableBody: document.getElementById("po-table-body"),
    poEmptyState: document.getElementById("po-empty-state"),
    detailBadges: document.getElementById("detail-header-badges"),
    detailAlerts: document.getElementById("detail-alerts"),
    detailLockNote: document.getElementById("detail-lock-note"),
    fieldPONumber: document.getElementById("field-po-number"),
    fieldPODate: document.getElementById("field-po-date"),
    fieldPODateDisplay: document.getElementById("field-po-date-display"),
    fieldVendor: document.getElementById("field-vendor-name"),
    fieldDocTotal: document.getElementById("field-doc-total"),
    calcTotalDisplay: document.getElementById("calc-total-display"),
    totalsMatchBadge: document.getElementById("totals-match-badge"),
    lineItemsBody: document.getElementById("line-items-body"),
    btnAddLine: document.getElementById("btn-add-line"),
    detailCreatorBar: document.getElementById("detail-creator-bar"),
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
      info: "bg-slate-100 border-slate-300 text-slate-800",
      success: "bg-emerald-50 border-emerald-200 text-emerald-800",
      error: "bg-rose-50 border-rose-200 text-rose-800",
    };
    els.toast.className = `mb-4 p-3 rounded-lg border text-sm ${styles[kind] || styles.info}`;
    els.toast.textContent = msg;
    els.toast.classList.remove("hidden");
    clearTimeout(showToast._t);
    showToast._t = setTimeout(() => els.toast.classList.add("hidden"), 5000);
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
      DRAFT: "bg-slate-100 text-slate-700 border-slate-300",
      SUBMITTED: "bg-amber-50 text-amber-800 border-amber-300",
      APPROVED: "bg-emerald-50 text-emerald-800 border-emerald-300",
      REJECTED: "bg-rose-50 text-rose-800 border-rose-300",
    };
    const cls = map[status] || map.DRAFT;
    return `<span class="inline-flex items-center px-2.5 py-0.5 rounded-full text-xs font-semibold border ${cls}">${escapeHTML(status)}</span>`;
  }

  function setLoggedOut() {
    state.user = null;
    state.currentPO = null;
    els.topbar.classList.add("hidden");
    els.viewDashboard.classList.add("hidden");
    els.viewDetail.classList.add("hidden");
    els.viewLogin.classList.remove("hidden");
  }

  function setLoggedIn(user) {
    state.user = user;
    const roles = [];
    if (user.is_creator) roles.push("Creator");
    if (user.is_approver) roles.push("Approver");
    els.userBadge.innerHTML = `
      <div class="text-sm font-semibold text-slate-900">${escapeHTML(user.username)}</div>
      <div class="text-xs text-slate-500">${escapeHTML(roles.join(" + "))}</div>
    `;
    els.topbar.classList.remove("hidden");
    els.viewLogin.classList.add("hidden");
    state.activeTab = user.is_creator ? "my" : "queue";
    renderDashboard();
  }

  async function init() {
    try {
      const data = await apiFetch("/api/auth/me");
      setLoggedIn(data.user);
    } catch {
      setLoggedOut();
    }
  }

  async function renderDashboard() {
    els.viewDetail.classList.add("hidden");
    els.viewDashboard.classList.remove("hidden");

    const tabs = [];
    if (state.user.is_creator) tabs.push({ id: "my", label: "My POs" });
    if (state.user.is_approver) tabs.push({ id: "queue", label: "Approval Queue (Submitted)" });
    if (state.user.is_approver) tabs.push({ id: "all", label: "All Visible POs" });

    els.dashboardTabs.innerHTML = tabs
      .map((t) => {
        const active = state.activeTab === t.id;
        return `<button data-tab="${t.id}" class="tab-btn px-3 py-1.5 text-sm font-medium rounded-md ${
          active ? "bg-slate-900 text-white" : "text-slate-600 hover:bg-slate-100"
        }">${escapeHTML(t.label)}</button>`;
      })
      .join("");

    els.dashboardTabs.querySelectorAll(".tab-btn").forEach((btn) => {
      btn.addEventListener("click", () => {
        state.activeTab = btn.dataset.tab;
        renderDashboard();
      });
    });

    if (state.user.is_creator) {
      els.creatorActions.classList.remove("hidden");
    } else {
      els.creatorActions.classList.add("hidden");
    }

    const scope = state.activeTab === "all" ? "" : state.activeTab;
    try {
      const data = await apiFetch(`/api/pos${scope ? `?scope=${encodeURIComponent(scope)}` : ""}`);
      state.pos = data.purchase_orders || [];
      renderPOTable();
    } catch (err) {
      showToast(err.message, "error");
    }
  }

  function renderPOTable() {
    if (state.pos.length === 0) {
      els.poTableBody.innerHTML = "";
      els.poEmptyState.classList.remove("hidden");
      return;
    }
    els.poEmptyState.classList.add("hidden");
    els.poTableBody.innerHTML = state.pos
      .map((po) => {
        const ownNote =
          state.user.is_approver && po.created_by === state.user.id && po.status === "SUBMITTED"
            ? `<span class="block text-[11px] text-slate-400">Own PO (cannot self-approve)</span>`
            : "";
        return `
        <tr class="hover:bg-slate-50">
          <td class="px-4 py-3 font-medium text-slate-900">${escapeHTML(po.po_number || "(Draft — unset)")}</td>
          <td class="px-4 py-3 text-slate-600">${escapeHTML(formatDateDDMMYYYY(po.po_date))}</td>
          <td class="px-4 py-3 text-slate-700">${escapeHTML(po.vendor_name || "—")}</td>
          <td class="px-4 py-3 text-slate-600">${escapeHTML(po.created_by_username || po.created_by)}${ownNote}</td>
          <td class="px-4 py-3 text-right font-mono">${escapeHTML(formatPaiseINR(po.document_total_paise))}</td>
          <td class="px-4 py-3"><span class="px-2 py-0.5 text-xs rounded bg-slate-100 text-slate-700">${escapeHTML(po.extraction_method)}</span></td>
          <td class="px-4 py-3">${statusBadgeHTML(po.status)}</td>
          <td class="px-4 py-3 text-right">
            <button data-open-id="${escapeHTML(po.id)}" class="open-po-btn px-3 py-1 text-xs font-medium rounded-md border border-slate-300 bg-white hover:bg-slate-100">Open</button>
          </td>
        </tr>`;
      })
      .join("");

    els.poTableBody.querySelectorAll(".open-po-btn").forEach((btn) => {
      btn.addEventListener("click", () => openPODetail(btn.dataset.openId));
    });
  }

  async function openPODetail(poID) {
    try {
      const data = await apiFetch(`/api/pos/${encodeURIComponent(poID)}`);
      state.isNewDraft = false;
      state.currentPO = data.purchase_order;
      renderDetailView();
    } catch (err) {
      showToast(err.message, "error");
    }
  }

  function openNewManualDraft() {
    state.isNewDraft = true;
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

  function renderDetailView(overrideIssues = null) {
    const po = state.currentPO;
    els.viewDashboard.classList.add("hidden");
    els.viewDetail.classList.remove("hidden");

    const canEdit = po.can_edit;

    els.detailBadges.innerHTML = `
      ${statusBadgeHTML(po.status)}
      <span class="px-2.5 py-0.5 text-xs rounded-full bg-slate-100 text-slate-700 border border-slate-200">Source: ${escapeHTML(po.extraction_method)}</span>
    `;
    els.detailLockNote.textContent = canEdit ? "Editable (Draft/Rejected)" : "Locked (Read-only)";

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

    // Creator & Approver action bars
    els.detailCreatorBar.classList.toggle("hidden", !canEdit);
    els.btnSubmitPO.textContent = po.status === "REJECTED" ? "Resubmit for Approval" : "Submit for Approval";
    els.btnSubmitPO.classList.toggle("hidden", state.isNewDraft);

    const showApproverBar = Boolean(po.can_approve || po.can_reject);
    els.detailApproverBar.classList.toggle("hidden", !showApproverBar);
    els.fieldDecisionRemark.value = "";

    // PDF panel
    els.pdfFilenameLabel.textContent = po.pdf_filename && po.pdf_filename !== "manual-entry" ? `File: ${po.pdf_filename}` : "Manual entry (no PDF attached yet)";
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

    // Action history
    const hist = po.action_history || [];
    if (hist.length === 0) {
      els.actionHistoryList.innerHTML = `<li class="text-slate-400">No recorded actions yet. Save draft to start audit log.</li>`;
    } else {
      els.actionHistoryList.innerHTML = hist
        .map((h) => {
          const remarkHTML = h.remark ? `<div class="mt-1 p-2 rounded bg-slate-50 border border-slate-200 text-slate-700">${escapeHTML(h.remark)}</div>` : "";
          const trans = h.from_status ? `${escapeHTML(h.from_status)} → ${escapeHTML(h.to_status)}` : escapeHTML(h.to_status);
          return `
          <li class="border-l-2 border-slate-300 pl-3 py-0.5">
            <div class="flex items-center justify-between gap-2">
              <span class="font-semibold text-slate-900">${escapeHTML(h.action)} <span class="font-normal text-slate-500">by ${escapeHTML(h.actor_username)}</span></span>
              <span class="text-slate-400">${escapeHTML(formatTimestamp(h.created_at))}</span>
            </div>
            <div class="text-slate-500">${trans}</div>
            ${remarkHTML}
          </li>`;
        })
        .join("");
    }
  }

  function renderAlerts(errors, warnings, extractionWarning) {
    const parts = [];
    if (extractionWarning && !warnings.some((w) => w.message === extractionWarning)) {
      parts.push(`<div class="p-3 rounded-lg bg-amber-50 border border-amber-200 text-amber-800 text-xs">${escapeHTML(extractionWarning)}</div>`);
    }
    for (const w of warnings) {
      parts.push(`<div class="p-3 rounded-lg bg-amber-50 border border-amber-200 text-amber-800 text-xs">${escapeHTML(w.message)}</div>`);
    }
    if (errors.length > 0) {
      const items = errors.map((e) => `<li>${escapeHTML(e.message)}</li>`).join("");
      parts.push(`<div class="p-3 rounded-lg bg-rose-50 border border-rose-200 text-rose-800 text-xs"><p class="font-semibold mb-1">Please fix before submitting:</p><ul class="list-disc pl-4 space-y-0.5">${items}</ul></div>`);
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

  function renderLineItems(items, canEdit) {
    if (items.length === 0) {
      els.lineItemsBody.innerHTML = `<tr><td colspan="6" class="px-2 py-4 text-center text-slate-400">No line items. Click "+ Add Line Item" to add rows.</td></tr>`;
      return;
    }
    els.lineItemsBody.innerHTML = items
      .map((item, idx) => {
        const dis = canEdit ? "" : "disabled";
        return `
        <tr>
          <td class="px-1.5 py-1.5"><input data-idx="${idx}" data-col="sku" type="text" value="${escapeHTML(item.sku)}" ${dis} class="po-input li-input w-full rounded border border-slate-300 px-2 py-1" /></td>
          <td class="px-1.5 py-1.5"><input data-idx="${idx}" data-col="description" type="text" value="${escapeHTML(item.description)}" ${dis} class="po-input li-input w-full rounded border border-slate-300 px-2 py-1" /></td>
          <td class="px-1.5 py-1.5"><input data-idx="${idx}" data-col="quantity" type="number" step="any" value="${escapeHTML(item.quantity)}" ${dis} class="po-input li-input w-full rounded border border-slate-300 px-2 py-1 text-right font-mono" /></td>
          <td class="px-1.5 py-1.5"><input data-idx="${idx}" data-col="unit_price_paise" type="text" value="${escapeHTML(paiseToInput(item.unit_price_paise))}" ${dis} class="po-input li-input w-full rounded border border-slate-300 px-2 py-1 text-right font-mono" /></td>
          <td class="px-1.5 py-1.5"><input data-idx="${idx}" data-col="line_total_paise" type="text" value="${escapeHTML(paiseToInput(item.line_total_paise))}" ${dis} class="po-input li-input w-full rounded border border-slate-300 px-2 py-1 text-right font-mono" /></td>
          <td class="px-1.5 py-1.5 text-center">${canEdit ? `<button data-remove-idx="${idx}" type="button" class="remove-li-btn text-rose-600 hover:text-rose-800 font-bold">&times;</button>` : ""}</td>
        </tr>`;
      })
      .join("");

    els.lineItemsBody.querySelectorAll(".li-input").forEach((inp) => {
      inp.addEventListener("input", () => {
        syncLineItemsFromDOM();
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
    if (items.length === 0) {
      els.calcTotalDisplay.textContent = "—";
      els.totalsMatchBadge.innerHTML = `<span class="text-amber-700 font-medium">Line items not checked</span>`;
      return;
    }
    const calcSum = items.reduce((acc, it) => acc + (Number(it.line_total_paise) || 0), 0);
    els.calcTotalDisplay.textContent = formatPaiseINR(calcSum);
    if (docPaise !== null && !Number.isNaN(docPaise) && Math.abs(calcSum - docPaise) <= 100) {
      els.totalsMatchBadge.innerHTML = `<span class="text-emerald-700 font-semibold">Totals Match</span>`;
    } else {
      els.totalsMatchBadge.innerHTML = `<span class="text-rose-700 font-semibold">Totals Mismatch</span>`;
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

  // Event bindings
  els.loginForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    els.loginError.classList.add("hidden");
    try {
      const data = await apiFetch("/api/auth/login", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          login: document.getElementById("login-username").value,
          password: document.getElementById("login-password").value,
        }),
      });
      els.loginForm.reset();
      setLoggedIn(data.user);
    } catch (err) {
      els.loginError.textContent = err.message;
      els.loginError.classList.remove("hidden");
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

  document.getElementById("btn-new-manual-po").addEventListener("click", openNewManualDraft);
  document.getElementById("btn-back-dashboard").addEventListener("click", renderDashboard);

  els.fieldDocTotal.addEventListener("input", updateTotalsPreview);
  els.fieldPODate.addEventListener("change", () => {
    els.fieldPODateDisplay.textContent = els.fieldPODate.value ? `(${formatDateDDMMYYYY(els.fieldPODate.value)})` : "";
  });

  els.btnAddLine.addEventListener("click", () => {
    syncLineItemsFromDOM();
    state.currentPO.line_items.push({ sku: "", description: "", quantity: 1, unit_price_paise: 0, line_total_paise: 0 });
    renderLineItems(state.currentPO.line_items, true);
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
    if (!file) return;
    const fd = new FormData();
    fd.append("file", file);
    try {
      const data = await apiFetch("/api/pos/upload", { method: "POST", body: fd });
      state.isNewDraft = false;
      state.currentPO = data.purchase_order;
      renderDetailView();
      showToast("PDF processed into draft PO.", "success");
    } catch (err) {
      showToast(err.message, "error");
    }
  });

  init();
})();
