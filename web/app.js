(() => {
  let ws = null;
  let myPlayerId = null;
  let currentState = null;
  let muted = false;
  let lastTurnId = null;
  let lastCommunityLen = 0;
  let localTimer = 0;
  let maxTurnSeconds = 30;

  // --- Web Audio API Synthesizer ---
  const audioCtx = new (window.AudioContext || window.webkitAudioContext)();

  function playTone(freq, type, duration, vol = 0.08) {
    if (muted) return;
    if (audioCtx.state === "suspended") audioCtx.resume();
    const osc = audioCtx.createOscillator();
    const gain = audioCtx.createGain();
    osc.type = type;
    osc.frequency.setValueAtTime(freq, audioCtx.currentTime);
    gain.gain.setValueAtTime(vol, audioCtx.currentTime);
    gain.gain.exponentialRampToValueAtTime(0.001, audioCtx.currentTime + duration);
    osc.connect(gain);
    gain.connect(audioCtx.destination);
    osc.start();
    osc.stop(audioCtx.currentTime + duration);
  }

  const sfx = {
    card: () => playTone(540, "triangle", 0.07, 0.06),
    chip: () => {
      playTone(1120, "sine", 0.05, 0.07);
      setTimeout(() => playTone(1480, "sine", 0.05, 0.05), 35);
    },
    turn: () => {
      playTone(660, "sine", 0.12, 0.08);
      setTimeout(() => playTone(880, "sine", 0.16, 0.08), 110);
    },
    win: () => {
      playTone(523.25, "triangle", 0.14, 0.09);
      setTimeout(() => playTone(659.25, "triangle", 0.14, 0.09), 110);
      setTimeout(() => playTone(783.99, "triangle", 0.25, 0.09), 220);
    }
  };

  // --- Local 1-second timer + SVG ring update ---
  const RING_CIRCUMFERENCE = 2 * Math.PI * 20; // r=20 -> ~125.66

  setInterval(() => {
    if (localTimer > 0) {
      localTimer--;
      const timerEl = document.querySelector(".turn-timer-val");
      if (timerEl) timerEl.textContent = ` ${localTimer}s`;
      const ringFg = document.querySelector(".active-turn .ring-fg");
      if (ringFg && maxTurnSeconds > 0) {
        const pct = Math.max(0, localTimer / maxTurnSeconds);
        ringFg.style.strokeDashoffset = RING_CIRCUMFERENCE * (1 - pct);
      }
    }
  }, 1000);

  // --- Avatar generator (Discord mascot vibe) ---
  const AVATAR_ICONS = ["🦊", "🐻", "🐼", "🐨", "🦁", "🐯", "🐸", "🐙", "👾", "🤖", "👻", "🚀"];
  const AVATAR_COLORS = ["#f43f5e", "#8b5cf6", "#3b82f6", "#10b981", "#f59e0b", "#ec4899", "#06b6d4"];

  function getAvatarStyle(name) {
    let hash = 0;
    for (let i = 0; i < name.length; i++) {
      hash = (hash * 31 + name.charCodeAt(i)) | 0;
    }
    hash = Math.abs(hash);
    return {
      icon: AVATAR_ICONS[hash % AVATAR_ICONS.length],
      bg: AVATAR_COLORS[hash % AVATAR_COLORS.length]
    };
  }

  // --- Lightweight Hand Hint Evaluator (shows your current hand badge) ---
  const RANK_MAP = { "2": 2, "3": 3, "4": 4, "5": 5, "6": 6, "7": 7, "8": 8, "9": 9, "T": 10, "J": 11, "Q": 12, "K": 13, "A": 14 };

  function detectCurrentHandName(holeCards, communityCards) {
    const raw = [...(holeCards || []), ...(communityCards || [])].filter((c) => c && c !== "??");
    if (raw.length < 2) return "";

    const cards = raw.map((c) => ({
      r: RANK_MAP[c.slice(0, -1)] || 0,
      s: c.slice(-1)
    }));

    const rankCounts = {};
    const suitCounts = {};
    cards.forEach((c) => {
      rankCounts[c.r] = (rankCounts[c.r] || 0) + 1;
      suitCounts[c.s] = (suitCounts[c.s] || 0) + 1;
    });

    const counts = Object.values(rankCounts).sort((a, b) => b - a);
    const isFlush = Object.values(suitCounts).some((cnt) => cnt >= 5);

    const uniqRanks = [...new Set(cards.map((c) => c.r))].sort((a, b) => b - a);
    if (uniqRanks.includes(14)) uniqRanks.push(1);
    let isStraight = false;
    let streak = 1;
    for (let i = 1; i < uniqRanks.length; i++) {
      if (uniqRanks[i - 1] - uniqRanks[i] === 1) {
        streak++;
        if (streak >= 5) isStraight = true;
      } else {
        streak = 1;
      }
    }

    if (isFlush && isStraight) return "STRAIGHT FLUSH";
    if (counts[0] === 4) return "FOUR OF A KIND";
    if (counts[0] === 3 && counts[1] >= 2) return "FULL HOUSE";
    if (isFlush) return "FLUSH";
    if (isStraight) return "STRAIGHT";
    if (counts[0] === 3) return "THREE OF A KIND";
    if (counts[0] === 2 && counts[1] === 2) return "TWO PAIR";
    if (counts[0] === 2) return "ONE PAIR";
    return "HIGH CARD";
  }

  // --- DOM & Networking ---
  const $ = (id) => document.getElementById(id);

  const savedNick = localStorage.getItem("pk_nickname");
  if (savedNick) $("nickname").value = savedNick;

  document.querySelectorAll(".tab-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      document.querySelectorAll(".tab-btn").forEach((b) => b.classList.remove("active"));
      document.querySelectorAll(".tab-panel").forEach((p) => p.classList.remove("active"));
      btn.classList.add("active");
      $("tab-" + btn.dataset.tab).classList.add("active");
    });
  });

  function showError(msg) {
    const el = $("lobby-error");
    el.textContent = msg;
    el.classList.remove("hidden");
    setTimeout(() => el.classList.add("hidden"), 4000);
  }

  function connectWS(onOpenPayload) {
    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    ws = new WebSocket(`${proto}//${location.host}/ws`);

    ws.onopen = () => ws.send(JSON.stringify(onOpenPayload));

    ws.onmessage = (ev) => {
      const msg = JSON.parse(ev.data);
      if (msg.type === "error") {
        showError(msg.error);
        return;
      }
      if (msg.type === "joined") {
        myPlayerId = msg.player_id;
        localStorage.setItem("pk_room", msg.room_code);
        localStorage.setItem("pk_token", msg.session_token);
        $("lobby-screen").classList.remove("active");
        $("game-screen").classList.add("active");
        return;
      }
      if (msg.type === "state" && msg.state) {
        renderState(msg.state);
      }
    };

    ws.onclose = () => {
      const room = localStorage.getItem("pk_room");
      const token = localStorage.getItem("pk_token");
      if (room && token && $("game-screen").classList.contains("active")) {
        setTimeout(() => {
          connectWS({
            type: "join_room",
            room_code: room,
            session_token: token,
            nickname: localStorage.getItem("pk_nickname") || ""
          });
        }, 1500);
      }
    };
  }

  function send(payload) {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(payload));
    }
  }

  $("btn-create").addEventListener("click", () => {
    const nick = $("nickname").value.trim() || "Host";
    localStorage.setItem("pk_nickname", nick);
    connectWS({
      type: "create_room",
      nickname: nick,
      start_stack: parseInt($("start-stack").value, 10) || 1000,
      big_blind: parseInt($("big-blind").value, 10) || 20,
      turn_seconds: parseInt($("turn-seconds").value, 10) || 0
    });
  });

  $("btn-join").addEventListener("click", () => {
    const nick = $("nickname").value.trim() || "Player";
    const code = $("room-code-input").value.trim().toUpperCase();
    if (code.length < 4) {
      showError("Введи корректный код комнаты");
      return;
    }
    localStorage.setItem("pk_nickname", nick);
    const savedRoom = localStorage.getItem("pk_room");
    const savedToken = savedRoom === code ? localStorage.getItem("pk_token") : "";
    connectWS({
      type: "join_room",
      nickname: nick,
      room_code: code,
      session_token: savedToken || ""
    });
  });

  $("room-code-badge").addEventListener("click", () => {
    if (!currentState) return;
    navigator.clipboard?.writeText(currentState.room_code);
    const el = $("display-room-code");
    const orig = el.textContent;
    el.textContent = "СКОПИРОВАНО!";
    setTimeout(() => (el.textContent = orig), 1200);
  });

  $("btn-mute").addEventListener("click", () => {
    muted = !muted;
    $("btn-mute").textContent = muted ? "🔇" : "🔊";
  });

  $("btn-leave").addEventListener("click", () => {
    localStorage.removeItem("pk_room");
    localStorage.removeItem("pk_token");
    if (ws) ws.close();
    location.reload();
  });

  $("btn-shutdown").addEventListener("click", async () => {
    if (!confirm("Остановить сервер pokernight-pp для всех игроков?")) return;
    try {
      await fetch("/api/shutdown", { method: "POST" });
      document.body.innerHTML = `
        <div style="display:flex;height:100vh;align-items:center;justify-content:center;flex-direction:column;gap:12px;color:#a5b4fc;font-family:sans-serif;">
          <h2 style="color:#f8fafc;">Сервер остановлен</h2>
          <p>Теперь эту вкладку можно закрыть.</p>
        </div>`;
    } catch (e) {
      alert("Остановить сервер можно только с компьютера хоста.");
    }
  });

  $("btn-start-game").addEventListener("click", () => send({ type: "start_game" }));
  $("btn-rebuy").addEventListener("click", () => {
    send({ type: "rebuy" });
    sfx.chip();
  });

  // --- Betting Controls ---
  const slider = $("raise-slider");
  const numInput = $("raise-input");
  const raiseBtn = $("btn-raise");

  function syncRaiseVal(val) {
    const min = parseInt(slider.min, 10);
    const max = parseInt(slider.max, 10);
    const clamped = Math.max(min, Math.min(max, parseInt(val, 10) || min));
    slider.value = clamped;
    numInput.value = clamped;
    raiseBtn.textContent = clamped >= max ? `ALL-IN ${clamped}` : `BET ${clamped}`;
  }

  slider.addEventListener("input", () => syncRaiseVal(slider.value));
  numInput.addEventListener("input", () => syncRaiseVal(numInput.value));

  document.querySelectorAll(".btn.preset").forEach((btn) => {
    btn.addEventListener("click", () => {
      if (!currentState) return;
      const pot = currentState.pot || currentState.big_blind * 2;
      const max = parseInt(slider.max, 10);
      const p = btn.dataset.preset;
      if (p === "half") syncRaiseVal(Math.floor(pot / 2));
      if (p === "pot") syncRaiseVal(pot);
      if (p === "allin") syncRaiseVal(max);
    });
  });

  $("btn-fold").addEventListener("click", () => send({ type: "action", action: "fold" }));
  $("btn-check-call").addEventListener("click", () => {
    if (!currentState) return;
    if (currentState.can_check) {
      send({ type: "action", action: "check" });
    } else {
      send({ type: "action", action: "call" });
      sfx.chip();
    }
  });
  $("btn-raise").addEventListener("click", () => {
    const amt = parseInt(numInput.value, 10);
    const max = parseInt(slider.max, 10);
    if (amt >= max) {
      send({ type: "action", action: "all_in" });
    } else {
      send({ type: "action", action: "raise", amount: amt });
    }
    sfx.chip();
  });

  // --- Card Renderer ---
  function renderCardHTML(code) {
    if (!code || code === "??") {
      return `<div class="card back"></div>`;
    }
    const suit = code.slice(-1);
    const rank = code.slice(0, -1).replace("T", "10");
    const isRed = suit === "♥" || suit === "♦";
    return `<div class="card ${isRed ? "red" : ""}">
      <div class="card-corner">
        <span>${rank}</span>
        <small>${suit}</small>
      </div>
      <span class="suit-big">${suit}</span>
    </div>`;
  }

  function renderState(st) {
    currentState = st;
    maxTurnSeconds = st.turn_seconds || 30;

    $("display-room-code").textContent = st.room_code;
    $("display-blinds").textContent = `Blinds ${st.small_blind}/${st.big_blind}`;
    $("pot-value").textContent = st.pot;

    const isLocalHost = location.hostname === "localhost" || location.hostname === "127.0.0.1";
    if (isLocalHost) $("btn-shutdown").classList.remove("hidden");

    // Community cards + empty slots (always 5 slots like Discord)
    const comm = st.community || [];
    if (comm.length > lastCommunityLen) sfx.card();
    lastCommunityLen = comm.length;
    let boardHTML = comm.map(renderCardHTML).join("");
    for (let i = comm.length; i < 5; i++) {
      boardHTML += `<div class="card-slot-empty"></div>`;
    }
    $("community-cards").innerHTML = boardHTML;

    // Center banner
    const banner = $("center-banner");
    if (st.payouts && st.payouts.length > 0) {
      banner.innerHTML = st.payouts
        .map((p) => `🏆 <strong>${escapeHtml(p.nickname)}</strong> +${p.amount} ${p.hand_name ? `(${p.hand_name})` : ""}`)
        .join("<br>");
      banner.classList.remove("hidden");
      sfx.win();
    } else if (st.phase === "Lobby") {
      banner.textContent = `Ожидание игроков (${st.players.length}/8)...`;
      banner.classList.remove("hidden");
    } else {
      banner.classList.add("hidden");
    }

    const inHand = st.phase !== "Lobby" && st.phase !== "Showdown" && st.phase !== "Complete";
    const startBtn = $("btn-start-game");
    if (st.is_host && !inHand && st.players.length >= 2) {
      startBtn.textContent = st.phase === "Lobby" ? "Начать игру" : "Следующая раздача";
      startBtn.classList.remove("hidden");
    } else {
      startBtn.classList.add("hidden");
    }

    const rebuyBtn = $("btn-rebuy");
    if (st.can_rebuy) rebuyBtn.classList.remove("hidden");
    else rebuyBtn.classList.add("hidden");

    // Seats
    const players = st.players || [];
    const myIdx = players.findIndex((p) => p.id === myPlayerId);
    const offset = myIdx >= 0 ? myIdx : 0;

    let seatsHTML = "";
    let isMyTurn = false;
    let myPlayerObj = null;

    players.forEach((p, idx) => {
      const visualPos = (idx - offset + 8) % 8;
      const isMe = p.id === myPlayerId;
      if (isMe) {
        myPlayerObj = p;
        isMyTurn = p.is_turn;
      }
      if (p.is_turn) {
        localTimer = st.time_remaining || 0;
        if (lastTurnId !== p.id) {
          lastTurnId = p.id;
          if (isMe) sfx.turn();
        }
      }
      const classes = [
        "seat",
        `seat-pos-${visualPos}`,
        isMe ? "is-me" : "",
        p.is_turn ? "active-turn" : "",
        p.folded ? "folded" : "",
        !p.connected ? "offline" : ""
      ].filter(Boolean).join(" ");

      const av = getAvatarStyle(p.nickname);
      const cardsHTML = (p.cards || []).map(renderCardHTML).join("");
      const pct = p.is_turn && maxTurnSeconds > 0 ? Math.max(0, localTimer / maxTurnSeconds) : 0;
      const dashOffset = RING_CIRCUMFERENCE * (1 - pct);
      const timerSpan = p.is_turn && localTimer > 0
        ? `<span class="turn-timer-val"> ${localTimer}s</span>`
        : "";
      const statusText = p.sitting_out
        ? "ЖДЕТ"
        : escapeHtml(p.last_action || "") + timerSpan;
      const myHandLabel = isMe && !p.folded && (p.cards || []).length === 2
        ? detectCurrentHandName(p.cards, comm)
        : "";

      seatsHTML += `<div class="${classes}">
        <div class="seat-cards">${cardsHTML}</div>
        <div class="seat-pod">
          <div class="avatar-wrap">
            <svg class="timer-ring" viewBox="0 0 44 44">
              <circle class="ring-bg" cx="22" cy="22" r="20"></circle>
              ${p.is_turn && st.turn_seconds > 0 ? `<circle class="ring-fg" cx="22" cy="22" r="20" stroke-dasharray="${RING_CIRCUMFERENCE}" stroke-dashoffset="${dashOffset}"></circle>` : ""}
            </svg>
            <div class="avatar-circle" style="background:${av.bg}">${av.icon}</div>
          </div>
          <div class="pod-info">
            <div class="seat-name">${escapeHtml(p.nickname)}</div>
            <div class="seat-stack">${p.stack}</div>
            <div class="seat-status">${statusText}</div>
          </div>
          ${p.is_dealer ? `<div class="dealer-btn">D</div>` : ""}
        </div>
        ${myHandLabel ? `<div class="hand-rank-badge">${myHandLabel}</div>` : ""}
        ${p.current_bet > 0 ? `<div class="bet-chip">${p.current_bet}</div>` : ""}
      </div>`;
    });
    $("seats-container").innerHTML = seatsHTML;

    // Action panel
    const actionPanel = $("action-panel");
    if (isMyTurn && myPlayerObj && inHand) {
      actionPanel.classList.remove("hidden");
      const checkCallBtn = $("btn-check-call");
      if (st.can_check) {
        checkCallBtn.textContent = "CHECK";
      } else {
        const callAmt = Math.min(st.to_call, myPlayerObj.stack);
        checkCallBtn.textContent = `CALL ${callAmt}`;
      }
      const maxTotal = myPlayerObj.stack + myPlayerObj.current_bet;
      const minTotal = Math.min(st.min_raise, maxTotal);
      slider.min = minTotal;
      slider.max = maxTotal;
      slider.step = Math.max(1, st.small_blind);
      numInput.min = minTotal;
      numInput.max = maxTotal;
      syncRaiseVal(minTotal);
    } else {
      actionPanel.classList.add("hidden");
    }

    const logBox = $("log-box");
    logBox.innerHTML = (st.logs || []).map((l) => `<div>${escapeHtml(l)}</div>`).join("");
    logBox.scrollTop = logBox.scrollHeight;
  }

  function escapeHtml(str) {
    return String(str)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;");
  }
})();