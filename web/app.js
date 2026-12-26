(function () {
  "use strict";

  const PAGE_SIZE = 10;

  const MODE_META = {
    modal_awal: {
      label: "Modal Awal",
      helper: "Catat dana awal yang tersedia di akun kas sebelum transaksi berjalan.",
      keteranganLabel: "Keterangan Modal Awal",
      placeholder: "Contoh: Modal kas awal toko hari ini",
      submitText: "Simpan Modal Awal",
      btnClass: "btn-primary",
      missingDesc: "Keterangan modal awal wajib diisi.",
    },
    masuk: {
      label: "Tambah Saldo",
      helper: "Catat penambahan uang ke akun kas beserta sumber asal uang tersebut.",
      keteranganLabel: "Dari Mana Uang Berasal",
      placeholder: "Contoh: Tambahan modal pemilik atau hasil penjualan tunai",
      submitText: "Simpan Tambah Saldo",
      btnClass: "btn-in",
      missingDesc: "Sumber asal uang wajib diisi.",
    },
    keluar: {
      label: "Keluarkan Uang",
      helper: "Catat pengeluaran kas beserta alasan penggunaan uang tersebut.",
      keteranganLabel: "Alasan Menggunakan Uang",
      placeholder: "Contoh: Pembelian bahan baku atau bayar listrik",
      submitText: "Catat Pengeluaran",
      btnClass: "btn-danger",
      missingDesc: "Alasan menggunakan uang wajib diisi.",
    },
    transfer: {
      label: "Transfer Kas",
      helper: "Pindahkan saldo antar akun kas tanpa mengubah total saldo keseluruhan.",
      keteranganLabel: "Catatan Transfer (Opsional)",
      placeholder: "Contoh: Setor tunai penjualan ke rekening bank",
      submitText: "Transfer Saldo",
      btnClass: "btn-primary",
      missingDesc: "",
    },
  };

  const state = {
    user: null,
    mode: "modal_awal",
    akun: [],
    filterAkun: "semua",
    filterJenis: "semua",
    filterDari: "",
    filterSampai: "",
    query: "",
    items: [],
    selectedIds: new Set(),
    totalCocok: 0,
    page: 1,
    editReturnFocus: null,
    deleteTarget: null,
    deleteReturnFocus: null,
    akunReturnFocus: null,
    passReturnFocus: null,
  };

  const el = {
    authLoading: document.getElementById("auth-loading"),
    loginView: document.getElementById("login-view"),
    loginForm: document.getElementById("login-form"),
    loginUsername: document.getElementById("login-username"),
    loginPassword: document.getElementById("login-password"),
    loginFeedback: document.getElementById("login-feedback"),
    loginSubmit: document.getElementById("login-submit"),
    appView: document.getElementById("app-view"),
    authActions: document.getElementById("auth-actions"),
    logoutBtn: document.getElementById("logout-btn"),
    openPassBtn: document.getElementById("open-pass-btn"),
    openAkunBtn: document.getElementById("open-akun-btn"),
    themeToggle: document.getElementById("theme-toggle"),
    saldoSaatIni: document.getElementById("saldo-saat-ini"),
    jumlahInfo: document.getElementById("jumlah-transaksi-info"),
    akunList: document.getElementById("akun-list"),
    totalModalAwal: document.getElementById("total-modal-awal"),
    totalMasuk: document.getElementById("total-masuk"),
    totalKeluar: document.getElementById("total-keluar"),
    tabs: Array.from(document.querySelectorAll(".mode-tab")),
    modeHelper: document.getElementById("mode-helper"),
    txForm: document.getElementById("tx-form"),
    singleAkunWrap: document.getElementById("single-akun-wrap"),
    transferAkunWrap: document.getElementById("transfer-akun-wrap"),
    txAkun: document.getElementById("tx-akun"),
    txDariAkun: document.getElementById("tx-dari-akun"),
    txKeAkun: document.getElementById("tx-ke-akun"),
    txNominal: document.getElementById("tx-nominal"),
    txNominalErr: document.getElementById("tx-nominal-err"),
    txTanggal: document.getElementById("tx-tanggal"),
    txTanggalErr: document.getElementById("tx-tanggal-err"),
    txKeteranganLabel: document.getElementById("tx-keterangan-label"),
    txKeterangan: document.getElementById("tx-keterangan"),
    txKeteranganErr: document.getElementById("tx-keterangan-err"),
    txSubmit: document.getElementById("tx-submit"),
    formFeedback: document.getElementById("form-feedback"),
    filterBtns: Array.from(document.querySelectorAll(".filter-btn")),
    filterAkun: document.getElementById("filter-akun"),
    filterDari: document.getElementById("filter-dari"),
    filterSampai: document.getElementById("filter-sampai"),
    searchInput: document.getElementById("search-input"),
    resetFilterBtn: document.getElementById("reset-filter-btn"),
    exportCsvLink: document.getElementById("export-csv-link"),
    refreshBtn: document.getElementById("refresh-btn"),
    ledgerCountInfo: document.getElementById("ledger-count-info"),
    recapCount: document.getElementById("recap-count"),
    recapModal: document.getElementById("recap-modal"),
    recapMasuk: document.getElementById("recap-masuk"),
    recapKeluar: document.getElementById("recap-keluar"),
    recapNeto: document.getElementById("recap-neto"),
    loadingBox: document.getElementById("ledger-loading"),
    errorBox: document.getElementById("ledger-error"),
    errorText: document.getElementById("ledger-error-text"),
    retryBtn: document.getElementById("retry-btn"),
    emptyBox: document.getElementById("ledger-empty"),
    emptyText: document.getElementById("ledger-empty-text"),
    emptyActionBtn: document.getElementById("empty-action-btn"),
    bulkBar: document.getElementById("bulk-bar"),
    selectAllTx: document.getElementById("select-all-tx"),
    bulkDeleteBtn: document.getElementById("bulk-delete-btn"),
    tableWrap: document.getElementById("ledger-table-wrap"),
    tbody: document.getElementById("ledger-tbody"),
    paginationWrap: document.getElementById("pagination-wrap"),
    paginationInfo: document.getElementById("pagination-info"),
    paginationPages: document.getElementById("pagination-pages"),
    editDialog: document.getElementById("edit-dialog"),
    editForm: document.getElementById("edit-form"),
    editId: document.getElementById("edit-id"),
    editAkun: document.getElementById("edit-akun"),
    editJenis: document.getElementById("edit-jenis"),
    editNominal: document.getElementById("edit-nominal"),
    editNominalErr: document.getElementById("edit-nominal-err"),
    editTanggal: document.getElementById("edit-tanggal"),
    editTanggalErr: document.getElementById("edit-tanggal-err"),
    editKeteranganLabel: document.getElementById("edit-keterangan-label"),
    editKeterangan: document.getElementById("edit-keterangan"),
    editKeteranganErr: document.getElementById("edit-keterangan-err"),
    editFeedback: document.getElementById("edit-feedback"),
    editCloseBtn: document.getElementById("edit-close-btn"),
    editCancelBtn: document.getElementById("edit-cancel-btn"),
    editSaveBtn: document.getElementById("edit-save-btn"),
    deleteDialog: document.getElementById("delete-dialog"),
    deleteDialogTitle: document.getElementById("delete-dialog-title"),
    deleteSummary: document.getElementById("delete-summary"),
    deleteFeedback: document.getElementById("delete-feedback"),
    deleteCloseBtn: document.getElementById("delete-close-btn"),
    deleteCancelBtn: document.getElementById("delete-cancel-btn"),
    deleteConfirmBtn: document.getElementById("delete-confirm-btn"),
    akunDialog: document.getElementById("akun-dialog"),
    akunForm: document.getElementById("akun-form"),
    akunNama: document.getElementById("akun-nama"),
    akunFeedback: document.getElementById("akun-feedback"),
    akunCloseBtn: document.getElementById("akun-close-btn"),
    akunCancelBtn: document.getElementById("akun-cancel-btn"),
    akunSaveBtn: document.getElementById("akun-save-btn"),
    passDialog: document.getElementById("pass-dialog"),
    passForm: document.getElementById("pass-form"),
    passUsername: document.getElementById("pass-username"),
    passOld: document.getElementById("pass-old"),
    passNew: document.getElementById("pass-new"),
    passConfirm: document.getElementById("pass-confirm"),
    passFeedback: document.getElementById("pass-feedback"),
    passCloseBtn: document.getElementById("pass-close-btn"),
    passCancelBtn: document.getElementById("pass-cancel-btn"),
    passSaveBtn: document.getElementById("pass-save-btn"),
  };

  function todayISO() {
    const now = new Date();
    const y = now.getFullYear();
    const m = String(now.getMonth() + 1).padStart(2, "0");
    const d = String(now.getDate()).padStart(2, "0");
    return y + "-" + m + "-" + d;
  }

  function formatRupiah(value) {
    const num = Number(value) || 0;
    const abs = Math.abs(num);
    return (num < 0 ? "-Rp " : "Rp ") + abs.toLocaleString("id-ID");
  }

  function formatTanggal(isoDate) {
    if (!isoDate) return "";
    const parts = isoDate.split("-");
    return parts.length === 3 ? parts[2] + "/" + parts[1] + "/" + parts[0] : isoDate;
  }

  function syncThemeUI() {
    const isDark = document.documentElement.dataset.theme === "dark";
    el.themeToggle.setAttribute("aria-pressed", String(isDark));
    el.themeToggle.textContent = isDark ? "Mode Terang" : "Mode Gelap";
  }

  function setAuthScreen(user) {
    state.user = user;
    el.authLoading.hidden = true;
    const loggedIn = Boolean(user);
    el.loginView.hidden = loggedIn;
    el.appView.hidden = !loggedIn;
    el.authActions.hidden = !loggedIn;
    resetPasswordVisibility(el.loginForm);
    if (loggedIn) {
      el.logoutBtn.textContent = "Keluar (" + user.username + ")";
    } else {
      el.loginPassword.value = "";
      el.loginUsername.focus();
    }
  }

  function showFeedback(node, msg, isError) {
    node.textContent = msg;
    node.className = "feedback " + (isError ? "is-error" : "is-success");
    node.hidden = false;
  }

  function hideFeedback(node) {
    node.hidden = true;
    node.textContent = "";
  }

  function setFieldError(input, errNode, msg) {
    if (msg) {
      input.setAttribute("aria-invalid", "true");
      errNode.textContent = msg;
      errNode.hidden = false;
    } else {
      input.removeAttribute("aria-invalid");
      errNode.textContent = "";
      errNode.hidden = true;
    }
  }

  function clearFieldErrors(form) {
    form.querySelectorAll("[aria-invalid='true']").forEach(function (node) {
      node.removeAttribute("aria-invalid");
    });
    form.querySelectorAll(".field-error").forEach(function (node) {
      node.hidden = true;
      node.textContent = "";
    });
  }

  function bindDialog(dialog, closeButtons, getReturnEl, onAfterClose) {
    closeButtons.forEach(function (btn) {
      btn.addEventListener("click", function () {
        if (dialog.open) dialog.close();
      });
    });
    dialog.addEventListener("close", function () {
      const target = getReturnEl();
      if (target && document.contains(target)) {
        target.focus();
      }
      if (onAfterClose) onAfterClose();
    });
  }

  function setPasswordVisible(btn, show) {
    const input = document.getElementById(btn.dataset.passwordTarget);
    if (input) input.type = show ? "text" : "password";
    btn.setAttribute("aria-pressed", String(show));
    btn.setAttribute("aria-label", (show ? "Sembunyikan " : "Tampilkan ") + (btn.dataset.label || "password"));
  }

  function resetPasswordVisibility(container) {
    container.querySelectorAll(".eye-toggle").forEach(function (btn) {
      setPasswordVisible(btn, false);
    });
  }

  function setMode(jenis) {
    if (!MODE_META[jenis]) return;
    state.mode = jenis;
    const meta = MODE_META[jenis];
    const isTransfer = jenis === "transfer";

    el.tabs.forEach(function (tab) {
      const selected = tab.dataset.jenis === jenis;
      tab.setAttribute("aria-selected", String(selected));
      tab.tabIndex = selected ? 0 : -1;
    });

    el.singleAkunWrap.hidden = isTransfer;
    el.transferAkunWrap.hidden = !isTransfer;
    el.txKeterangan.required = !isTransfer;
    el.modeHelper.textContent = meta.helper;
    el.txKeteranganLabel.textContent = meta.keteranganLabel;
    el.txKeterangan.placeholder = meta.placeholder;
    el.txSubmit.textContent = meta.submitText;
    el.txSubmit.className = "btn btn-full " + meta.btnClass;
    clearFieldErrors(el.txForm);
    hideFeedback(el.formFeedback);
  }

  function setEditKeteranganLabel(jenis) {
    const meta = MODE_META[jenis] || MODE_META.modal_awal;
    el.editKeteranganLabel.textContent = meta.keteranganLabel;
  }

  function validateInputs(jenis, nominalEl, nominalErrEl, tanggalEl, tanggalErrEl, ketEl, ketErrEl, allowBlankDesc) {
    const meta = MODE_META[jenis] || MODE_META.modal_awal;
    let firstInvalid = null;

    const nominalVal = Number(nominalEl.value);
    if (!nominalEl.value || !Number.isInteger(nominalVal) || nominalVal <= 0) {
      setFieldError(nominalEl, nominalErrEl, "Nominal harus bilangan bulat lebih dari 0.");
      firstInvalid = firstInvalid || nominalEl;
    } else {
      setFieldError(nominalEl, nominalErrEl, "");
    }

    if (!tanggalEl.value) {
      setFieldError(tanggalEl, tanggalErrEl, "Tanggal wajib diisi.");
      firstInvalid = firstInvalid || tanggalEl;
    } else {
      setFieldError(tanggalEl, tanggalErrEl, "");
    }

    const ketVal = ketEl.value.trim();
    if (!allowBlankDesc && !ketVal) {
      setFieldError(ketEl, ketErrEl, meta.missingDesc);
      firstInvalid = firstInvalid || ketEl;
    } else {
      setFieldError(ketEl, ketErrEl, "");
    }

    if (firstInvalid) {
      firstInvalid.focus();
      return null;
    }

    return {
      jenis: jenis,
      nominal: nominalVal,
      tanggal: tanggalEl.value,
      keterangan: ketVal,
    };
  }

  function syncAccountSelect(selectEl, accounts, includeAll) {
    const prev = selectEl.value;
    selectEl.replaceChildren();
    if (includeAll) {
      const optAll = document.createElement("option");
      optAll.value = "semua";
      optAll.textContent = "Semua Akun";
      selectEl.appendChild(optAll);
    }
    accounts.forEach(function (ak) {
      const opt = document.createElement("option");
      opt.value = String(ak.id);
      opt.textContent = ak.nama;
      selectEl.appendChild(opt);
    });
    if (prev && Array.from(selectEl.options).some(function (o) { return o.value === prev; })) {
      selectEl.value = prev;
    }
  }

  function renderAccounts(accounts) {
    state.akun = accounts || [];
    syncAccountSelect(el.txAkun, state.akun, false);
    syncAccountSelect(el.txDariAkun, state.akun, false);
    syncAccountSelect(el.txKeAkun, state.akun, false);
    syncAccountSelect(el.editAkun, state.akun, false);
    syncAccountSelect(el.filterAkun, state.akun, true);

    if (state.akun.length >= 2 && el.txDariAkun.value === el.txKeAkun.value) {
      el.txKeAkun.value = String(state.akun[1].id);
    }

    el.akunList.replaceChildren();
    state.akun.forEach(function (ak) {
      const li = document.createElement("li");
      li.className = "akun-item";
      const nameSpan = document.createElement("span");
      nameSpan.textContent = ak.nama + ":";
      const balStrong = document.createElement("strong");
      balStrong.textContent = formatRupiah(ak.saldo);
      li.append(nameSpan, balStrong);
      if (state.akun.length > 1) {
        const delBtn = document.createElement("button");
        delBtn.type = "button";
        delBtn.className = "btn btn-outline btn-compact akun-del-btn";
        delBtn.textContent = "Hapus";
        delBtn.setAttribute("aria-label", "Hapus akun kas " + ak.nama);
        delBtn.addEventListener("click", function () {
          openDeleteAkunDialog(ak, delBtn);
        });
        li.appendChild(delBtn);
      }
      el.akunList.appendChild(li);
    });
  }

  function renderSummary(r, recap) {
    if (r) {
      el.saldoSaatIni.textContent = formatRupiah(r.saldo_saat_ini);
      el.totalModalAwal.textContent = formatRupiah(r.total_modal_awal);
      el.totalMasuk.textContent = "+ " + formatRupiah(r.total_masuk);
      el.totalKeluar.textContent = "- " + formatRupiah(r.total_keluar);
      el.jumlahInfo.textContent = r.jumlah_transaksi === 0
        ? "Belum ada transaksi tercatat"
        : r.jumlah_transaksi + " total transaksi di semua akun";
      renderAccounts(r.akun || []);
    }
    if (recap) {
      state.totalCocok = recap.total_cocok || 0;
      el.recapCount.textContent = state.totalCocok + " transaksi";
      el.recapModal.textContent = formatRupiah(recap.total_modal_awal);
      el.recapMasuk.textContent = "+ " + formatRupiah(recap.total_masuk);
      el.recapKeluar.textContent = "- " + formatRupiah(recap.total_keluar);
      el.recapNeto.textContent = formatRupiah(recap.selisih_bersih);
      el.recapNeto.className = "tabular " + (recap.selisih_bersih < 0 ? "value-out" : "value-in");
    }
  }

  function setLedgerViewState(view) {
    el.loadingBox.hidden = view !== "loading";
    el.errorBox.hidden = view !== "error";
    el.emptyBox.hidden = view !== "empty";
    el.tableWrap.hidden = view !== "table";
    el.bulkBar.hidden = view !== "table";
    if (view !== "table") {
      el.paginationWrap.hidden = true;
    }
  }

  function syncBulkUI() {
    const count = state.selectedIds.size;
    el.bulkDeleteBtn.disabled = count === 0;
    el.bulkDeleteBtn.textContent = "Hapus Terpilih (" + count + ")";
    const visibleCount = state.items.length;
    el.selectAllTx.checked = visibleCount > 0 && count === visibleCount;
    el.selectAllTx.indeterminate = count > 0 && count < visibleCount;
  }

  function buildFilterQuery(offset) {
    const params = new URLSearchParams();
    if (state.filterAkun && state.filterAkun !== "semua") params.set("akun_id", state.filterAkun);
    if (state.filterJenis && state.filterJenis !== "semua") params.set("jenis", state.filterJenis);
    if (state.filterDari) params.set("dari", state.filterDari);
    if (state.filterSampai) params.set("sampai", state.filterSampai);
    if (state.query.trim() !== "") params.set("q", state.query.trim());
    if (typeof offset === "number") {
      params.set("limit", String(PAGE_SIZE));
      params.set("offset", String(offset));
    }
    return params.toString();
  }

  function updateExportLink() {
    const qs = buildFilterQuery(null);
    el.exportCsvLink.href = "/api/transaksi/export" + (qs ? "?" + qs : "");
  }

  function hasActiveFilter() {
    return (
      state.filterAkun !== "semua" ||
      state.filterJenis !== "semua" ||
      state.filterDari !== "" ||
      state.filterSampai !== "" ||
      state.query.trim() !== ""
    );
  }

  function buildPageList(current, total) {
    if (total <= 7) {
      return Array.from({ length: total }, function (_, i) { return i + 1; });
    }
    const pages = [1];
    const start = Math.max(2, current - 1);
    const end = Math.min(total - 1, current + 1);
    if (start > 2) pages.push("...");
    for (let p = start; p <= end; p++) pages.push(p);
    if (end < total - 1) pages.push("...");
    pages.push(total);
    return pages;
  }

  function renderPagination() {
    const totalPages = Math.max(1, Math.ceil(state.totalCocok / PAGE_SIZE));
    el.paginationWrap.hidden = totalPages <= 1;
    el.paginationPages.replaceChildren();
    if (totalPages <= 1) return;

    el.paginationInfo.textContent = "Halaman " + state.page + " dari " + totalPages;
    const frag = document.createDocumentFragment();

    function makeBtn(label, targetPage, opts) {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "btn page-btn " + (opts.active ? "btn-primary" : "btn-outline");
      btn.textContent = label;
      if (opts.ariaLabel) btn.setAttribute("aria-label", opts.ariaLabel);
      if (opts.active) btn.setAttribute("aria-current", "page");
      if (opts.disabled) btn.disabled = true;
      else btn.addEventListener("click", function () { loadLedger(targetPage); });
      return btn;
    }

    frag.appendChild(makeBtn("Sebelumnya", state.page - 1, {
      disabled: state.page <= 1,
      ariaLabel: "Halaman sebelumnya",
    }));

    buildPageList(state.page, totalPages).forEach(function (entry) {
      if (entry === "...") {
        const span = document.createElement("span");
        span.className = "page-ellipsis";
        span.setAttribute("aria-hidden", "true");
        span.textContent = "...";
        frag.appendChild(span);
      } else {
        frag.appendChild(makeBtn(String(entry), entry, {
          active: entry === state.page,
          ariaLabel: "Halaman " + entry,
        }));
      }
    });

    frag.appendChild(makeBtn("Berikutnya", state.page + 1, {
      disabled: state.page >= totalPages,
      ariaLabel: "Halaman berikutnya",
    }));

    el.paginationPages.appendChild(frag);
  }

  function renderRows(items, totalAll) {
    state.selectedIds.clear();
    el.tbody.replaceChildren();
    syncBulkUI();
    if (state.totalCocok === 0) {
      el.ledgerCountInfo.textContent = "0 transaksi cocok";
    } else {
      const start = (state.page - 1) * PAGE_SIZE + 1;
      const end = start + items.length - 1;
      el.ledgerCountInfo.textContent = "Menampilkan " + start + " sampai " + end + " dari " + state.totalCocok + " transaksi cocok";
    }

    if (items.length === 0) {
      if (hasActiveFilter() && totalAll > 0) {
        el.emptyText.textContent = "Tidak ada transaksi yang cocok dengan filter atau rentang tanggal saat ini.";
        el.emptyActionBtn.textContent = "Reset Filter";
        el.emptyActionBtn.dataset.action = "reset";
      } else {
        el.emptyText.textContent = "Belum ada catatan kas. Mulai dengan mengisi modal awal pada formulir Catat Transaksi Kas.";
        el.emptyActionBtn.textContent = "Isi Modal Awal";
        el.emptyActionBtn.dataset.action = "focus-modal";
      }
      setLedgerViewState("empty");
      return;
    }

    const fragment = document.createDocumentFragment();
    items.forEach(function (item) {
      const tr = document.createElement("tr");

      const tdCheck = document.createElement("td");
      tdCheck.className = "col-check cell-check";
      const checkLabel = document.createElement("label");
      checkLabel.className = "tx-select-label";
      const cb = document.createElement("input");
      cb.type = "checkbox";
      cb.className = "tx-select-cb";
      cb.value = String(item.id);
      cb.setAttribute("aria-label", "Pilih transaksi " + item.keterangan);
      cb.addEventListener("change", function () {
        if (cb.checked) state.selectedIds.add(item.id);
        else state.selectedIds.delete(item.id);
        syncBulkUI();
      });
      const checkText = document.createElement("span");
      checkText.className = "tx-select-text";
      checkText.textContent = "Pilih";
      checkLabel.append(cb, checkText);
      tdCheck.appendChild(checkLabel);

      const tdDate = document.createElement("td");
      tdDate.dataset.label = "Tanggal";
      tdDate.className = "tabular";
      tdDate.textContent = formatTanggal(item.tanggal);

      const tdDetail = document.createElement("td");
      tdDetail.dataset.label = "Akun, Jenis & Keterangan";
      tdDetail.className = "cell-detail";
      const badgeRow = document.createElement("div");
      badgeRow.className = "badge-row";
      const akunTag = document.createElement("span");
      akunTag.className = "akun-tag";
      akunTag.textContent = item.akun_nama;
      const badge = document.createElement("span");
      badge.className = "kind-badge is-" + item.jenis;
      badge.textContent = MODE_META[item.jenis] ? MODE_META[item.jenis].label : item.jenis;
      badgeRow.append(akunTag, badge);
      const desc = document.createElement("p");
      desc.className = "tx-desc";
      desc.textContent = item.keterangan;
      tdDetail.append(badgeRow, desc);

      const tdNominal = document.createElement("td");
      tdNominal.dataset.label = "Nominal";
      tdNominal.className = "col-num tabular";
      const amtSpan = document.createElement("span");
      amtSpan.className = "amount-text " + (item.jenis === "keluar" ? "value-out" : "value-in");
      amtSpan.textContent = (item.jenis === "keluar" ? "- " : "+ ") + formatRupiah(item.nominal);
      tdNominal.appendChild(amtSpan);

      const tdSaldo = document.createElement("td");
      tdSaldo.dataset.label = "Saldo Akun";
      tdSaldo.className = "col-num tabular";
      tdSaldo.textContent = formatRupiah(item.saldo_setelah);

      const tdActions = document.createElement("td");
      tdActions.dataset.label = "Aksi";
      tdActions.className = "col-actions cell-actions";
      const actionBox = document.createElement("div");
      actionBox.className = "row-actions";

      const editBtn = document.createElement("button");
      editBtn.type = "button";
      editBtn.className = "btn btn-outline btn-compact";
      editBtn.textContent = "Edit";
      editBtn.setAttribute("aria-label", "Edit transaksi " + item.keterangan);
      editBtn.addEventListener("click", function () {
        openEditDialog(item, editBtn);
      });

      const delBtn = document.createElement("button");
      delBtn.type = "button";
      delBtn.className = "btn btn-outline btn-compact";
      delBtn.textContent = "Hapus";
      delBtn.setAttribute("aria-label", "Hapus transaksi " + item.keterangan);
      delBtn.addEventListener("click", function () {
        openDeleteDialog(item, delBtn);
      });

      actionBox.append(editBtn, delBtn);
      tdActions.appendChild(actionBox);
      tr.append(tdCheck, tdDate, tdDetail, tdNominal, tdSaldo, tdActions);
      fragment.appendChild(tr);
    });

    el.tbody.appendChild(fragment);
    syncBulkUI();
    setLedgerViewState("table");
    renderPagination();
  }

  function isOfflineNative() {
    return Boolean(window.sikemasLocal && window.sikemasLocal.isNativeOffline());
  }

  async function apiRequest(url, options) {
    if (isOfflineNative()) {
      try {
        return await window.sikemasLocal.request(url, options);
      } catch (err) {
        if (err && err.status === 401 && state.user) {
          setAuthScreen(null);
          showFeedback(el.loginFeedback, err.message || "Sesi berakhir, silakan masuk kembali.", true);
        }
        throw err;
      }
    }
    const res = await fetch(url, options);
    const data = await res.json().catch(function () {
      return {};
    });
    if (res.status === 401 && state.user) {
      setAuthScreen(null);
      showFeedback(el.loginFeedback, data.error || "Sesi berakhir, silakan masuk kembali.", true);
      throw new Error(data.error || "Sesi berakhir.");
    }
    if (!res.ok) {
      throw new Error(data.error || "Permintaan gagal diproses (" + res.status + ").");
    }
    return data;
  }

  async function loadLedger(targetPage) {
    if (typeof targetPage === "number" && targetPage >= 1) {
      state.page = targetPage;
    }
    setLedgerViewState("loading");
    el.refreshBtn.disabled = true;
    updateExportLink();

    try {
      const offset = (state.page - 1) * PAGE_SIZE;
      const data = await apiRequest("/api/transaksi?" + buildFilterQuery(offset));
      const items = data.items || [];
      const totalCocok = data.rekap_periode ? (data.rekap_periode.total_cocok || 0) : items.length;
      if (items.length === 0 && totalCocok > 0 && state.page > 1) {
        return loadLedger(Math.ceil(totalCocok / PAGE_SIZE));
      }
      state.items = items;
      renderSummary(data.ringkasan, data.rekap_periode);
      renderRows(state.items, data.ringkasan ? data.ringkasan.jumlah_transaksi : state.items.length);
    } catch (err) {
      if (!state.user) return;
      el.errorText.textContent = "Gagal memuat catatan kas: " + err.message;
      setLedgerViewState("error");
    } finally {
      el.refreshBtn.disabled = false;
    }
  }

  function resetAllFilters() {
    state.filterAkun = "semua";
    state.filterJenis = "semua";
    state.filterDari = "";
    state.filterSampai = "";
    state.query = "";
    el.filterAkun.value = "semua";
    el.filterDari.value = "";
    el.filterSampai.value = "";
    el.searchInput.value = "";
    el.filterBtns.forEach(function (b) {
      const active = b.dataset.filter === "semua";
      b.classList.toggle("is-active", active);
      b.setAttribute("aria-pressed", String(active));
    });
    loadLedger(1);
  }

  function openEditDialog(item, triggerEl) {
    state.editReturnFocus = triggerEl;
    clearFieldErrors(el.editForm);
    hideFeedback(el.editFeedback);
    el.editId.value = String(item.id);
    el.editAkun.value = String(item.akun_id);
    el.editJenis.value = item.jenis;
    el.editNominal.value = String(item.nominal);
    el.editTanggal.value = item.tanggal;
    el.editKeterangan.value = item.keterangan;
    setEditKeteranganLabel(item.jenis);
    el.editDialog.showModal();
    el.editNominal.focus();
  }

  function openDeleteDialog(item, triggerEl) {
    state.deleteTarget = { kind: "transaksi", item: item };
    state.deleteReturnFocus = triggerEl;
    hideFeedback(el.deleteFeedback);
    el.deleteDialogTitle.textContent = "Hapus Transaksi";
    el.deleteConfirmBtn.textContent = "Ya, Hapus Transaksi";
    const label = MODE_META[item.jenis] ? MODE_META[item.jenis].label : item.jenis;
    el.deleteSummary.textContent =
      item.akun_nama + " | " + label + " sebesar " + formatRupiah(item.nominal) + " pada " + formatTanggal(item.tanggal) + " (" + item.keterangan + ").";
    el.deleteDialog.showModal();
    el.deleteCancelBtn.focus();
  }

  function openBulkDeleteDialog(ids, triggerEl) {
    state.deleteTarget = { kind: "bulk", ids: ids };
    state.deleteReturnFocus = triggerEl;
    hideFeedback(el.deleteFeedback);
    el.deleteDialogTitle.textContent = "Hapus Transaksi Terpilih";
    el.deleteConfirmBtn.textContent = "Ya, Hapus " + ids.length + " Transaksi";
    el.deleteSummary.textContent =
      ids.length + " transaksi terpilih akan dihapus sekaligus. Penghapusan dibatalkan otomatis jika saldo salah satu akun akan menjadi negatif.";
    if (!el.deleteDialog.open) el.deleteDialog.showModal();
    el.deleteCancelBtn.focus();
  }

  function openDeleteAkunDialog(ak, triggerEl) {
    state.deleteTarget = { kind: "akun", akun: ak };
    state.deleteReturnFocus = triggerEl;
    hideFeedback(el.deleteFeedback);
    el.deleteDialogTitle.textContent = "Hapus Akun Kas";
    el.deleteConfirmBtn.textContent = "Ya, Hapus Akun";
    el.deleteSummary.textContent =
      "Akun \"" + ak.nama + "\" (saldo " + formatRupiah(ak.saldo) + "). Akun hanya dapat dihapus jika belum memiliki transaksi.";
    if (!el.deleteDialog.open) el.deleteDialog.showModal();
    el.deleteCancelBtn.focus();
  }

  async function initSession() {
    try {
      let user;
      if (isOfflineNative()) {
        user = await window.sikemasLocal.request("/api/me");
      } else {
        const res = await fetch("/api/me");
        if (!res.ok) {
          setAuthScreen(null);
          return;
        }
        user = await res.json();
      }
      setAuthScreen(user);
      await loadLedger(1);
    } catch (err) {
      setAuthScreen(null);
      if (err && err.status !== 401) {
        showFeedback(el.loginFeedback, "Server belum terjangkau: " + err.message, true);
      }
    }
  }

  function initEvents() {
    el.themeToggle.addEventListener("click", function () {
      const next = document.documentElement.dataset.theme === "dark" ? "light" : "dark";
      document.documentElement.dataset.theme = next;
      localStorage.setItem("sikemas_theme", next);
      syncThemeUI();
    });

    el.loginForm.addEventListener("submit", async function (e) {
      e.preventDefault();
      hideFeedback(el.loginFeedback);
      const username = el.loginUsername.value.trim();
      const password = el.loginPassword.value;
      if (!username || !password) {
        showFeedback(el.loginFeedback, "Username dan password wajib diisi.", true);
        return;
      }
      el.loginSubmit.disabled = true;
      try {
        let data;
        if (isOfflineNative()) {
          data = await window.sikemasLocal.request("/api/login", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ username: username, password: password }),
          });
        } else {
          const res = await fetch("/api/login", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ username: username, password: password }),
          });
          data = await res.json().catch(function () { return {}; });
          if (!res.ok) {
            throw new Error(data.error || "Gagal masuk.");
          }
        }
        setAuthScreen(data);
        await loadLedger(1);
      } catch (err) {
        showFeedback(el.loginFeedback, err.message, true);
      } finally {
        el.loginSubmit.disabled = false;
      }
    });

    el.logoutBtn.addEventListener("click", async function () {
      if (isOfflineNative()) {
        await window.sikemasLocal.request("/api/logout", { method: "POST" }).catch(function () {});
      } else {
        await fetch("/api/logout", { method: "POST" }).catch(function () {});
      }
      state.items = [];
      hideFeedback(el.loginFeedback);
      setAuthScreen(null);
    });

    el.exportCsvLink.addEventListener("click", async function (e) {
      const desktopApp = window.go && window.go.main && window.go.main.DesktopApp;
      if (desktopApp && typeof desktopApp.SaveCSV === "function") {
        e.preventDefault();
        try {
          const res = await fetch(el.exportCsvLink.href);
          if (!res.ok) throw new Error("Gagal mengekspor CSV.");
          const csvText = await res.text();
          const filename = "sikemas-mutasi-" + todayISO().replace(/-/g, "") + ".csv";
          const saved = await desktopApp.SaveCSV(filename, csvText);
          if (saved) showFeedback(el.formFeedback, "File CSV berhasil disimpan.", false);
        } catch (err) {
          showFeedback(el.formFeedback, "Gagal mengekspor CSV: " + err.message, true);
        }
        return;
      }
      if (!isOfflineNative()) return;
      e.preventDefault();
      try {
        const qs = buildFilterQuery(null);
        const res = await window.sikemasLocal.request("/api/transaksi/export" + (qs ? "?" + qs : ""), { method: "GET" });
        const filename = "sikemas-mutasi-" + todayISO().replace(/-/g, "") + ".csv";
        const plugins = window.Capacitor && window.Capacitor.Plugins;
        if (plugins && plugins.Filesystem && plugins.Share) {
          await plugins.Filesystem.writeFile({
            path: filename,
            data: res.csv,
            directory: "CACHE",
            encoding: "utf8",
          });
          const uriRes = await plugins.Filesystem.getUri({ path: filename, directory: "CACHE" });
          await plugins.Share.share({
            title: "Ekspor Mutasi Kas SiKeMas",
            url: uriRes.uri,
          });
        } else {
          const blob = new Blob([res.csv], { type: "text/csv;charset=utf-8;" });
          const dlUrl = URL.createObjectURL(blob);
          const a = document.createElement("a");
          a.href = dlUrl;
          a.download = filename;
          a.click();
          URL.revokeObjectURL(dlUrl);
        }
      } catch (err) {
        if (err && /cancel/i.test(String(err.message || ""))) return;
        showFeedback(el.formFeedback, "Gagal mengekspor CSV: " + err.message, true);
      }
    });

    el.tabs.forEach(function (tab, idx) {
      tab.addEventListener("click", function () {
        setMode(tab.dataset.jenis);
      });
      tab.addEventListener("keydown", function (e) {
        let nextIdx = -1;
        if (e.key === "ArrowRight") nextIdx = (idx + 1) % el.tabs.length;
        else if (e.key === "ArrowLeft") nextIdx = (idx - 1 + el.tabs.length) % el.tabs.length;
        else if (e.key === "Home") nextIdx = 0;
        else if (e.key === "End") nextIdx = el.tabs.length - 1;
        if (nextIdx >= 0) {
          e.preventDefault();
          const target = el.tabs[nextIdx];
          setMode(target.dataset.jenis);
          target.focus();
        }
      });
    });

    el.txForm.addEventListener("submit", async function (e) {
      e.preventDefault();
      hideFeedback(el.formFeedback);
      const isTransfer = state.mode === "transfer";
      const parsed = validateInputs(
        state.mode,
        el.txNominal,
        el.txNominalErr,
        el.txTanggal,
        el.txTanggalErr,
        el.txKeterangan,
        el.txKeteranganErr,
        isTransfer
      );
      if (!parsed) return;

      el.txSubmit.disabled = true;
      try {
        let url = "/api/transaksi";
        let body = {
          akun_id: Number(el.txAkun.value),
          jenis: parsed.jenis,
          nominal: parsed.nominal,
          tanggal: parsed.tanggal,
          keterangan: parsed.keterangan,
        };
        if (isTransfer) {
          url = "/api/transfer";
          body = {
            dari_akun_id: Number(el.txDariAkun.value),
            ke_akun_id: Number(el.txKeAkun.value),
            nominal: parsed.nominal,
            tanggal: parsed.tanggal,
            keterangan: parsed.keterangan,
          };
        }
        const res = await apiRequest(url, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        });
        el.txNominal.value = "";
        el.txKeterangan.value = "";
        el.txTanggal.value = todayISO();
        showFeedback(el.formFeedback, res.message || "Transaksi berhasil dicatat.", false);
        await loadLedger(1);
      } catch (err) {
        showFeedback(el.formFeedback, err.message, true);
      } finally {
        el.txSubmit.disabled = false;
      }
    });

    el.filterBtns.forEach(function (btn) {
      btn.addEventListener("click", function () {
        state.filterJenis = btn.dataset.filter;
        el.filterBtns.forEach(function (b) {
          const active = b === btn;
          b.classList.toggle("is-active", active);
          b.setAttribute("aria-pressed", String(active));
        });
        loadLedger(1);
      });
    });

    el.filterAkun.addEventListener("change", function () {
      state.filterAkun = el.filterAkun.value;
      loadLedger(1);
    });
    el.filterDari.addEventListener("change", function () {
      state.filterDari = el.filterDari.value;
      loadLedger(1);
    });
    el.filterSampai.addEventListener("change", function () {
      state.filterSampai = el.filterSampai.value;
      loadLedger(1);
    });

    let searchTimer = null;
    el.searchInput.addEventListener("input", function () {
      state.query = el.searchInput.value;
      window.clearTimeout(searchTimer);
      searchTimer = window.setTimeout(function () {
        loadLedger(1);
      }, 180);
    });

    el.resetFilterBtn.addEventListener("click", resetAllFilters);
    el.refreshBtn.addEventListener("click", function () { loadLedger(state.page); });
    el.retryBtn.addEventListener("click", function () { loadLedger(state.page); });

    el.emptyActionBtn.addEventListener("click", function () {
      if (el.emptyActionBtn.dataset.action === "reset") {
        resetAllFilters();
      } else {
        setMode("modal_awal");
        el.txNominal.focus();
      }
    });

    el.editJenis.addEventListener("change", function () {
      setEditKeteranganLabel(el.editJenis.value);
    });

    bindDialog(
      el.editDialog,
      [el.editCloseBtn, el.editCancelBtn],
      function () { return state.editReturnFocus; },
      function () { state.editReturnFocus = null; }
    );
    bindDialog(
      el.deleteDialog,
      [el.deleteCloseBtn, el.deleteCancelBtn],
      function () { return state.deleteReturnFocus; },
      function () { state.deleteReturnFocus = null; state.deleteTarget = null; }
    );
    bindDialog(
      el.akunDialog,
      [el.akunCloseBtn, el.akunCancelBtn],
      function () { return state.akunReturnFocus; },
      function () { state.akunReturnFocus = null; }
    );
    bindDialog(
      el.passDialog,
      [el.passCloseBtn, el.passCancelBtn],
      function () { return state.passReturnFocus; },
      function () {
        state.passReturnFocus = null;
        resetPasswordVisibility(el.passForm);
      }
    );

    el.editForm.addEventListener("submit", async function (e) {
      e.preventDefault();
      hideFeedback(el.editFeedback);
      const parsed = validateInputs(
        el.editJenis.value,
        el.editNominal,
        el.editNominalErr,
        el.editTanggal,
        el.editTanggalErr,
        el.editKeterangan,
        el.editKeteranganErr,
        false
      );
      if (!parsed) return;

      el.editSaveBtn.disabled = true;
      try {
        const res = await apiRequest("/api/transaksi/" + encodeURIComponent(el.editId.value), {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            akun_id: Number(el.editAkun.value),
            jenis: parsed.jenis,
            nominal: parsed.nominal,
            tanggal: parsed.tanggal,
            keterangan: parsed.keterangan,
          }),
        });
        el.editDialog.close();
        showFeedback(el.formFeedback, res.message || "Transaksi berhasil diperbarui.", false);
        await loadLedger(state.page);
      } catch (err) {
        showFeedback(el.editFeedback, err.message, true);
      } finally {
        el.editSaveBtn.disabled = false;
      }
    });

    el.selectAllTx.addEventListener("change", function () {
      const checked = el.selectAllTx.checked;
      state.selectedIds.clear();
      el.tbody.querySelectorAll(".tx-select-cb").forEach(function (cb) {
        cb.checked = checked;
        if (checked) state.selectedIds.add(Number(cb.value));
      });
      syncBulkUI();
    });

    el.bulkDeleteBtn.addEventListener("click", function () {
      const ids = Array.from(state.selectedIds);
      if (ids.length === 0) return;
      openBulkDeleteDialog(ids, el.bulkDeleteBtn);
    });

    el.deleteConfirmBtn.addEventListener("click", async function () {
      const target = state.deleteTarget;
      if (!target) return;
      hideFeedback(el.deleteFeedback);
      el.deleteConfirmBtn.disabled = true;
      try {
        let res;
        if (target.kind === "bulk") {
          res = await apiRequest("/api/transaksi/bulk-delete", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ ids: target.ids }),
          });
        } else {
          const isAkun = target.kind === "akun";
          const url = isAkun
            ? "/api/akun/" + encodeURIComponent(target.akun.id)
            : "/api/transaksi/" + encodeURIComponent(target.item.id);
          res = await apiRequest(url, { method: "DELETE" });
          if (isAkun && state.filterAkun === String(target.akun.id)) {
            state.filterAkun = "semua";
            el.filterAkun.value = "semua";
          }
        }
        el.deleteDialog.close();
        showFeedback(el.formFeedback, res.message || "Data berhasil dihapus.", false);
        await loadLedger(state.page);
      } catch (err) {
        showFeedback(el.deleteFeedback, err && err.message ? err.message : "Gagal menghapus data.", true);
      } finally {
        el.deleteConfirmBtn.disabled = false;
      }
    });

    el.openAkunBtn.addEventListener("click", function () {
      state.akunReturnFocus = el.openAkunBtn;
      hideFeedback(el.akunFeedback);
      el.akunNama.value = "";
      el.akunDialog.showModal();
      el.akunNama.focus();
    });

    el.akunForm.addEventListener("submit", async function (e) {
      e.preventDefault();
      hideFeedback(el.akunFeedback);
      const nama = el.akunNama.value.trim();
      if (!nama) {
        showFeedback(el.akunFeedback, "Nama akun kas wajib diisi.", true);
        el.akunNama.focus();
        return;
      }
      el.akunSaveBtn.disabled = true;
      try {
        const res = await apiRequest("/api/akun", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ nama: nama }),
        });
        el.akunDialog.close();
        showFeedback(el.formFeedback, res.message || "Akun kas ditambahkan.", false);
        await loadLedger(state.page);
      } catch (err) {
        showFeedback(el.akunFeedback, err.message, true);
      } finally {
        el.akunSaveBtn.disabled = false;
      }
    });

    el.openPassBtn.addEventListener("click", function () {
      state.passReturnFocus = el.openPassBtn;
      hideFeedback(el.passFeedback);
      resetPasswordVisibility(el.passForm);
      el.passUsername.value = state.user ? state.user.username : "";
      el.passOld.value = "";
      el.passNew.value = "";
      el.passConfirm.value = "";
      el.passDialog.showModal();
      el.passUsername.focus();
    });

    document.querySelectorAll(".eye-toggle").forEach(function (btn) {
      btn.addEventListener("click", function () {
        const input = document.getElementById(btn.dataset.passwordTarget);
        if (!input) return;
        setPasswordVisible(btn, input.type === "password");
      });
    });

    el.passForm.addEventListener("submit", async function (e) {
      e.preventDefault();
      hideFeedback(el.passFeedback);
      const nextUsername = el.passUsername.value.trim();
      const oldPass = el.passOld.value;
      const newPass = el.passNew.value;
      const confirmPass = el.passConfirm.value;
      if (nextUsername.length < 3) {
        showFeedback(el.passFeedback, "Nama pengguna minimal 3 karakter.", true);
        el.passUsername.focus();
        return;
      }
      if (!oldPass) {
        showFeedback(el.passFeedback, "Password saat ini wajib diisi.", true);
        el.passOld.focus();
        return;
      }
      if ((newPass || confirmPass) && newPass.length < 6) {
        showFeedback(el.passFeedback, "Password baru minimal 6 karakter.", true);
        el.passNew.focus();
        return;
      }
      if (newPass !== confirmPass) {
        showFeedback(el.passFeedback, "Konfirmasi password baru tidak cocok.", true);
        el.passConfirm.focus();
        return;
      }
      if (state.user && nextUsername === state.user.username && !newPass) {
        showFeedback(el.passFeedback, "Belum ada perubahan nama pengguna atau password baru.", true);
        return;
      }
      el.passSaveBtn.disabled = true;
      try {
        const res = await apiRequest("/api/me", {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            username: nextUsername,
            password_lama: oldPass,
            password_baru: newPass,
          }),
        });
        setAuthScreen({ id: res.id, username: res.username });
        el.passDialog.close();
        showFeedback(el.formFeedback, res.message || "Akun pengguna berhasil diperbarui.", false);
      } catch (err) {
        showFeedback(el.passFeedback, err.message, true);
      } finally {
        el.passSaveBtn.disabled = false;
      }
    });
  }

  syncThemeUI();
  el.txTanggal.value = todayISO();
  setMode("modal_awal");
  initEvents();
  initSession();
})();
