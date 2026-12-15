// Execute with Playwright MCP browser_run_code_unsafe using this file as filename.
// Set ROOMS_TEST_URL when the server is not running at http://localhost:9779.
async (page) => {
  const baseURL =
    typeof process !== "undefined" && process.env && process.env.ROOMS_TEST_URL
      ? process.env.ROOMS_TEST_URL.replace(/\/$/, "")
      : "http://localhost:9779";
  const timeout = 20000;
  const checks = [];
  const extraContexts = [];

  function assert(condition, step, detail) {
    if (!condition) {
      throw new Error(`${step}: ${detail}`);
    }
  }

  function mark(step) {
    checks.push(step);
  }

  async function newIndependentPage() {
    const browser = page.context().browser();
    assert(Boolean(browser), "Create isolated browser context", "page has no browser instance");
    const context = await browser.newContext();
    extraContexts.push(context);
    return { context, page: await context.newPage() };
  }

  async function submitAndWaitForNavigation(targetPage, button, step) {
    const navigation = targetPage.waitForNavigation({
      waitUntil: "domcontentloaded",
      timeout,
    });
    const [response] = await Promise.all([navigation, button.click()]);
    assert(Boolean(response), step, "form submission did not produce a document response");
    return response;
  }

  async function waitForRoom(targetPage, { code, status, playerCount }, step) {
    await targetPage.waitForFunction(
      ({ code, status, playerCount }) => {
        const state = document.querySelector("#room-state");
        if (!state || state.dataset.roomCode !== code) return false;
        if (status && state.dataset.status !== status) return false;
        if (playerCount !== undefined) {
          const rows = state.querySelectorAll(
            "[data-player-id][data-x][data-y][data-health]",
          );
          if (rows.length !== playerCount) return false;
        }
        return true;
      },
      { code, status, playerCount },
      { timeout },
    ).catch((error) => {
      throw new Error(`${step}: room state did not reach requested code/status/roster (${error.message})`);
    });
  }

  async function visibleSnapshot(targetPage) {
    return targetPage.locator("#room-state").evaluate((state) => {
      const grid = state.querySelector(".map-grid");
      const players = Array.from(
        state.querySelectorAll("[data-player-id][data-x][data-y][data-health]"),
      )
        .map((row) => ({
          id: row.getAttribute("data-player-id"),
          x: row.getAttribute("data-x"),
          y: row.getAttribute("data-y"),
          health: row.getAttribute("data-health"),
          name: row.querySelector(".crew-name")?.textContent?.trim() || "",
          text: row.textContent || "",
        }))
        .sort((left, right) => left.id.localeCompare(right.id));
      const cells = Array.from(state.querySelectorAll(".room-cell"), (cell) => ({
        x: Number(cell.getAttribute("data-x")),
        y: Number(cell.getAttribute("data-y")),
        charted: cell.classList.contains("charted-room"),
        uncharted: cell.classList.contains("uncharted-room"),
        viewer: cell.classList.contains("viewer-position"),
      })).sort((left, right) => left.y - right.y || left.x - right.x);
      const walls = Array.from(state.querySelectorAll(".map-wall"), (line) => ({
        type: line.getAttribute("data-wall-type") || "",
        x: Number(line.getAttribute("data-x")),
        y: Number(line.getAttribute("data-y")),
        stroke: line.getAttribute("stroke") || "",
        geometry: [
          line.getAttribute("x1"),
          line.getAttribute("y1"),
          line.getAttribute("x2"),
          line.getAttribute("y2"),
        ].join(","),
      })).sort(
        (left, right) =>
          left.type.localeCompare(right.type) ||
          left.x - right.x ||
          left.y - right.y ||
          left.geometry.localeCompare(right.geometry),
      );
      const markers = Array.from(
        state.querySelectorAll(
          ".map-marker[data-player-id], .map-marker-accessible-player[data-player-id], .map-marker-group-badge",
        ),
        (marker) => {
          const cell = marker.closest(".room-cell");
          return {
            id: marker.getAttribute("data-player-id") || "",
            x: cell ? Number(cell.getAttribute("data-x")) : -1,
            y: cell ? Number(cell.getAttribute("data-y")) : -1,
            kind: marker.classList.contains("map-marker-accessible-player")
              ? "group-player"
              : marker.classList.contains("map-marker-group-badge")
                ? "group"
                : marker.classList.contains("viewer-marker")
                  ? "viewer"
                  : "crew",
            label: (marker.querySelector(".map-marker-label")?.textContent || marker.textContent || "").trim(),
          };
        },
      ).sort(
        (left, right) =>
          left.id.localeCompare(right.id) ||
          left.kind.localeCompare(right.kind) ||
          left.x - right.x ||
          left.y - right.y ||
          left.label.localeCompare(right.label),
      );
      const viewerCell = cells.find((cell) => cell.viewer);
      return {
        code: state.getAttribute("data-room-code"),
        status: state.getAttribute("data-status"),
        revision: state.getAttribute("data-revision"),
        currentRoom: state.getAttribute("data-current-room") || "",
        players,
        map: {
          gridStyle: grid ? grid.getAttribute("style") || "" : "",
          cellCount: cells.length,
          chartedCount: cells.filter((cell) => cell.charted).length,
          unchartedCount: cells.filter((cell) => cell.uncharted).length,
          cells,
          viewerCell: viewerCell ? `${viewerCell.x},${viewerCell.y}` : "",
          walls,
          markers,
        },
      };
    });
  }

  async function apiSnapshot(targetPage, code, step) {
    const response = await targetPage.context().request.get(`${baseURL}/rooms/${code}/state`, {
      maxRedirects: 0,
    });
    assert(response.status() === 200, step, `GET state returned ${response.status()}, expected 200`);
    const markup = await response.text();
    return targetPage.evaluate((html) => {
      const documentCopy = new DOMParser().parseFromString(html, "text/html");
      const state = documentCopy.querySelector("#room-state");
      if (!state) return null;
      const grid = state.querySelector(".map-grid");
      const players = Array.from(
        state.querySelectorAll("[data-player-id][data-x][data-y][data-health]"),
      )
        .map((row) => ({
          id: row.getAttribute("data-player-id"),
          x: row.getAttribute("data-x"),
          y: row.getAttribute("data-y"),
          health: row.getAttribute("data-health"),
          name: row.querySelector(".crew-name")?.textContent?.trim() || "",
          text: row.textContent || "",
        }))
        .sort((left, right) => left.id.localeCompare(right.id));
      const cells = Array.from(state.querySelectorAll(".room-cell"), (cell) => ({
        x: Number(cell.getAttribute("data-x")),
        y: Number(cell.getAttribute("data-y")),
        charted: cell.classList.contains("charted-room"),
        uncharted: cell.classList.contains("uncharted-room"),
        viewer: cell.classList.contains("viewer-position"),
      })).sort((left, right) => left.y - right.y || left.x - right.x);
      const walls = Array.from(state.querySelectorAll(".map-wall"), (line) => ({
        type: line.getAttribute("data-wall-type") || "",
        x: Number(line.getAttribute("data-x")),
        y: Number(line.getAttribute("data-y")),
        stroke: line.getAttribute("stroke") || "",
        geometry: [
          line.getAttribute("x1"),
          line.getAttribute("y1"),
          line.getAttribute("x2"),
          line.getAttribute("y2"),
        ].join(","),
      })).sort(
        (left, right) =>
          left.type.localeCompare(right.type) ||
          left.x - right.x ||
          left.y - right.y ||
          left.geometry.localeCompare(right.geometry),
      );
      const markers = Array.from(
        state.querySelectorAll(
          ".map-marker[data-player-id], .map-marker-accessible-player[data-player-id], .map-marker-group-badge",
        ),
        (marker) => {
          const cell = marker.closest(".room-cell");
          return {
            id: marker.getAttribute("data-player-id") || "",
            x: cell ? Number(cell.getAttribute("data-x")) : -1,
            y: cell ? Number(cell.getAttribute("data-y")) : -1,
            kind: marker.classList.contains("map-marker-accessible-player")
              ? "group-player"
              : marker.classList.contains("map-marker-group-badge")
                ? "group"
                : marker.classList.contains("viewer-marker")
                  ? "viewer"
                  : "crew",
            label: (marker.querySelector(".map-marker-label")?.textContent || marker.textContent || "").trim(),
          };
        },
      ).sort(
        (left, right) =>
          left.id.localeCompare(right.id) ||
          left.kind.localeCompare(right.kind) ||
          left.x - right.x ||
          left.y - right.y ||
          left.label.localeCompare(right.label),
      );
      const viewerCell = cells.find((cell) => cell.viewer);
      return {
        code: state.getAttribute("data-room-code"),
        status: state.getAttribute("data-status"),
        revision: state.getAttribute("data-revision"),
        currentRoom: state.getAttribute("data-current-room") || "",
        players,
        map: {
          gridStyle: grid ? grid.getAttribute("style") || "" : "",
          cellCount: cells.length,
          chartedCount: cells.filter((cell) => cell.charted).length,
          unchartedCount: cells.filter((cell) => cell.uncharted).length,
          cells,
          viewerCell: viewerCell ? `${viewerCell.x},${viewerCell.y}` : "",
          walls,
          markers,
        },
      };
    }, markup);
  }

  function mapStructure(snapshot) {
    const map = snapshot.map || {};
    return {
      gridStyle: map.gridStyle || "",
      cellCount: map.cellCount || 0,
      chartedCount: map.chartedCount || 0,
      unchartedCount: map.unchartedCount || 0,
      cells: (map.cells || []).map(({ x, y, charted, uncharted }) => ({ x, y, charted, uncharted })),
      walls: map.walls || [],
    };
  }

  function markerPositions(snapshot) {
    return (snapshot.map.markers || [])
      .filter((marker) => marker.id)
      .map(({ id, x, y }) => ({ id, x, y }))
      .sort(
        (left, right) =>
          left.id.localeCompare(right.id) || left.x - right.x || left.y - right.y,
      );
  }

  function assertMarkersMatchRoster(snapshot, step) {
    const actual = markerPositions(snapshot);
    const expected = snapshot.players
      .map((player) => ({ id: player.id, x: Number(player.x), y: Number(player.y) }))
      .sort(
        (left, right) =>
          left.id.localeCompare(right.id) || left.x - right.x || left.y - right.y,
      );
    assert(
      JSON.stringify(actual) === JSON.stringify(expected),
      step,
      `map markers do not match roster positions: markers=${JSON.stringify(actual)}, roster=${JSON.stringify(expected)}`,
    );
  }

  function wallKey(wall) {
    return `${wall.type}:${wall.x}:${wall.y}:${wall.stroke}:${wall.geometry}`;
  }

  function assertMapRenderSnapshot(snapshot, step) {
    const map = snapshot.map || {};
    const gridStyle = String(map.gridStyle || "");
    const columns = gridStyle.match(/grid-template-columns:\s*repeat\((\d+),/);
    const rows = gridStyle.match(/grid-template-rows:\s*repeat\((\d+),/);
    assert(
      Boolean(columns && rows),
      step,
      `map grid dimensions missing from inline style: ${JSON.stringify(gridStyle)}`,
    );
    const width = Number(columns[1]);
    const length = Number(rows[1]);
    assert(
      Number.isInteger(width) && width > 0 && Number.isInteger(length) && length > 0,
      step,
      `map grid dimensions are invalid: width=${columns[1]}, length=${rows[1]}`,
    );
    assert(
      map.cellCount === width * length && Array.isArray(map.cells) && map.cells.length === map.cellCount,
      step,
      `map room cells do not match grid dimensions ${width}x${length}: ${JSON.stringify(mapStructure(snapshot))}`,
    );
    assert(
      map.chartedCount > 0 &&
        map.chartedCount <= map.cellCount &&
        map.chartedCount + map.unchartedCount === map.cellCount,
      step,
      `map charted/uncharted room counts are inconsistent: charted=${map.chartedCount}, uncharted=${map.unchartedCount}, cells=${map.cellCount}`,
    );
    const viewerCell = map.cells.find((cell) => cell.viewer);
    assert(
      Boolean(viewerCell) && viewerCell.charted,
      step,
      `charted viewer-position cell missing from map: ${JSON.stringify({ viewerCell: map.viewerCell, chartedCount: map.chartedCount })}`,
    );
    assert(
      Array.isArray(map.markers) && map.markers.length > 0,
      step,
      "map has no player markers",
    );
    assert(
      map.markers.some((marker) => marker.kind === "viewer" && marker.id),
      step,
      `map has no viewer marker: ${JSON.stringify(map.markers)}`,
    );
    for (const wall of map.walls || []) {
      assert(
        typeof wall.type === "string" && wall.type.length > 0 &&
          Number.isInteger(wall.x) && Number.isInteger(wall.y) &&
          typeof wall.stroke === "string" && wall.stroke.length > 0 &&
          typeof wall.geometry === "string" && wall.geometry.length > 0,
        step,
        `visible SVG wall line has incomplete geometry/type/stroke: ${JSON.stringify(wall)}`,
      );
    }
  }

  function playerByID(snapshot, id) {
    return snapshot.players.find((player) => player.id === id);
  }

  function playerStats(player) {
    return player && { x: player.x, y: player.y, health: player.health, name: player.name };
  }

  function assertSameStats(actual, expected, step) {
    assert(
      JSON.stringify(playerStats(actual)) === JSON.stringify(playerStats(expected)),
      step,
      `player position, health, or character name changed: expected ${JSON.stringify(playerStats(expected))}, got ${JSON.stringify(playerStats(actual))}`,
    );
  }

  async function fillHomeJoin(targetPage, code, username) {
    await targetPage.goto(baseURL, { waitUntil: "domcontentloaded", timeout });
    const form = targetPage.locator("form[action='/rooms/join']");
    await form.locator("input[name='code']").fill(code);
    await form.locator("input[name='username']").fill(username);
    return form.getByRole("button", { name: "Join room", exact: true });
  }

  async function waitForViewerLocked(targetPage, step) {
    await targetPage.waitForFunction(
      () => document.querySelector("#room-state")?.dataset.viewerLocked === "true",
      null,
      { timeout },
    ).catch((error) => {
      throw new Error(`${step}: viewer action did not lock in (${error.message})`);
    });
  }

  async function submitWaitAction(targetPage, code, step) {
    const lifeStatus = await targetPage
      .locator("#room-state .player-row-viewer .crew-life-status")
      .textContent()
      .catch(() => "");
    if ((lifeStatus || "").trim() === "INACTIVE") {
      return false;
    }
    const response = await targetPage.context().request.post(`${baseURL}/rooms/${code}/actions`, {
      form: { action: "wait" },
      headers: { "HX-Request": "true" },
      maxRedirects: 0,
    });
    assert(response.status() === 200, step, `wait action returned ${response.status()}, expected 200`);
    return true;
  }

  try {
    // 1. Create host room through the home form and preserve original session cookie.
    await page.goto(baseURL, { waitUntil: "domcontentloaded", timeout });
    const createForm = page.locator("form[action='/rooms']");
    await createForm.locator("input[name='username']").fill("Cassian");
    await submitAndWaitForNavigation(
      page,
      createForm.getByRole("button", { name: "Create room", exact: true }),
      "Create host room",
    );
    await page.locator("#room-state").waitFor({ state: "visible", timeout });
    const initialHost = await visibleSnapshot(page);
    const primaryCode = initialHost.code;
    assert(
      /^[A-Z0-9]{6}$/.test(primaryCode || ""),
      "Create host room",
      `expected canonical six-character room code, got ${JSON.stringify(primaryCode)}`,
    );
    await waitForRoom(page, { code: primaryCode, status: "lobby", playerCount: 1 }, "Create host room");
    const hostID = initialHost.players[0] && initialHost.players[0].id;
    assert(Boolean(hostID), "Create host room", "host roster row has no player ID");
    assertMapRenderSnapshot(initialHost, "Create host room");
    assertMarkersMatchRoster(initialHost, "Create host room");
    const originalCookies = await page.context().cookies(baseURL);
    assert(originalCookies.length > 0, "Capture original session", "host session has no cookies");
    const originalCookieValues = originalCookies.map(({ name, value }) => ({ name, value }));

    const oldSession = await newIndependentPage();
    await oldSession.context.addCookies(originalCookies);
    mark("Host created canonical lobby with one player, map, stats, and original session cookie");

    // 2. Join same room from independent context and verify shared map and host SSE updates.
    const peer = await newIndependentPage();
    const peerJoinButton = await fillHomeJoin(peer.page, primaryCode, "Scout");
    await submitAndWaitForNavigation(peer.page, peerJoinButton, "Join primary room with Scout username");
    await waitForRoom(
      peer.page,
      { code: primaryCode, status: "lobby", playerCount: 2 },
      "Join primary room with Scout username",
    );
    await page
      .locator("#room-state [data-player-id][data-x][data-y][data-health]")
      .nth(1)
      .waitFor({ state: "attached", timeout });
    await waitForRoom(page, { code: primaryCode, status: "lobby", playerCount: 2 }, "Host roster SSE update");
    const peerSnapshot = await visibleSnapshot(peer.page);
    const hostAfterJoin = await visibleSnapshot(page);
    assertMapRenderSnapshot(peerSnapshot, "Join primary room");
    assertMapRenderSnapshot(hostAfterJoin, "Host roster SSE update");
    const joinedIDs = peerSnapshot.players.map((player) => player.id);
    assert(new Set(joinedIDs).size === 2, "Join primary room", "duplicate roster player IDs found");
    assert(joinedIDs.includes(hostID), "Join primary room", "host ID missing from peer roster");
    const scoutPlayer = peerSnapshot.players.find((player) => player.id !== hostID);
    assert(
      Boolean(scoutPlayer) && scoutPlayer.id !== hostID,
      "Join primary room with Scout username",
      "new participant does not have a player ID distinct from the host",
    );
    const peerViewerName = ((await peer.page.locator(".viewer-name").textContent()) || "").trim();
    assert(
      Boolean(scoutPlayer.name),
      "Join primary room with Scout username",
      "participant has no generated character name",
    );
    assert(
      scoutPlayer.name === peerViewerName,
      "Join primary room with Scout username",
      `roster character name ${JSON.stringify(scoutPlayer.name)} does not match viewer name ${JSON.stringify(peerViewerName)}`,
    );
    assert(
      scoutPlayer.name !== "Scout",
      "Join primary room with Scout username",
      "generated character name unexpectedly matches Scout login username",
    );
    assert(
      JSON.stringify(mapStructure(peerSnapshot)) === JSON.stringify(mapStructure(initialHost)),
      "Join primary room",
      "peer sees different map charting, visible walls, or grid dimensions",
    );
    assert(
      JSON.stringify(mapStructure(hostAfterJoin)) === JSON.stringify(mapStructure(peerSnapshot)),
      "Host roster SSE update",
      "host and peer map charting or visible walls differ after Scout joined",
    );
    assert(
      JSON.stringify(markerPositions(hostAfterJoin)) === JSON.stringify(markerPositions(peerSnapshot)),
      "Join primary room",
      `host and peer map marker IDs/positions differ: host=${JSON.stringify(markerPositions(hostAfterJoin))}, peer=${JSON.stringify(markerPositions(peerSnapshot))}`,
    );
    assertMarkersMatchRoster(peerSnapshot, "Join primary room");
    assertMarkersMatchRoster(hostAfterJoin, "Host roster SSE update");
    const hostViewerMarker = hostAfterJoin.map.markers.find((marker) => marker.kind === "viewer");
    const peerViewerMarker = peerSnapshot.map.markers.find((marker) => marker.kind === "viewer");
    assert(
      hostViewerMarker?.id === hostID && peerViewerMarker?.id === scoutPlayer.id,
      "Join primary room",
      `viewer markers do not follow each viewer: host=${JSON.stringify(hostViewerMarker)}, peer=${JSON.stringify(peerViewerMarker)}`,
    );
    mark(`Independent Scout login joined as character ${scoutPlayer.name}; host SSE update showed two players, matching charted map and walls, and markers for both players`);

    // 3. Create another room with same username; room identity and state remain isolated.
    const isolated = await newIndependentPage();
    await isolated.page.goto(baseURL, { waitUntil: "domcontentloaded", timeout });
    const isolatedCreate = isolated.page.locator("form[action='/rooms']");
    await isolatedCreate.locator("input[name='username']").fill("Cassian");
    await submitAndWaitForNavigation(
      isolated.page,
      isolatedCreate.getByRole("button", { name: "Create room", exact: true }),
      "Create isolated room",
    );
    await isolated.page.locator("#room-state").waitFor({ state: "visible", timeout });
    const isolatedInitial = await visibleSnapshot(isolated.page);
    assert(
      /^[A-Z0-9]{6}$/.test(isolatedInitial.code || "") && isolatedInitial.code !== primaryCode,
      "Create isolated room",
      `second room code invalid or reused: ${JSON.stringify(isolatedInitial.code)}`,
    );
    await waitForRoom(
      isolated.page,
      { code: isolatedInitial.code, status: "lobby", playerCount: 1 },
      "Create isolated room",
    );
    const isolatedID = isolatedInitial.players[0] && isolatedInitial.players[0].id;
    assert(Boolean(isolatedID) && isolatedID !== hostID, "Create isolated room", "player ID was not isolated");
    assertMapRenderSnapshot(isolatedInitial, "Create isolated room");
    assertMarkersMatchRoster(isolatedInitial, "Create isolated room");
    mark("Same username created separate lobby with distinct code and player ID");

    // 4. Start room, observe peer SSE updates, and move or verify rejected invalid direction.
    await page.getByRole("button", { name: "Start game", exact: true }).click();
    await waitForRoom(page, { code: primaryCode, status: "active", playerCount: 2 }, "Start primary game");
    await waitForRoom(
      peer.page,
      { code: primaryCode, status: "active", playerCount: 2 },
      "Peer observes active game",
    );
    const activeBeforeMove = await visibleSnapshot(page);
    const hostBeforeMove = playerByID(activeBeforeMove, hostID);
    assert(Boolean(hostBeforeMove), "Start primary game", "host row missing after start");
    const directions = ["north", "south", "east", "west"];
    let availableDirection = null;
    for (const direction of directions) {
      const button = page.getByRole("button", { name: `Move ${direction}`, exact: true });
      if (await button.isEnabled()) {
        availableDirection = direction;
        break;
      }
    }

    let movement = { result: "blocked-start", direction: null, from: playerStats(hostBeforeMove), to: playerStats(hostBeforeMove) };
    if (availableDirection) {
      const deltas = {
        north: { x: 0, y: 1 },
        south: { x: 0, y: -1 },
        east: { x: 1, y: 0 },
        west: { x: -1, y: 0 },
      };
      const delta = deltas[availableDirection];
      const expectedX = Number(hostBeforeMove.x) + delta.x;
      const expectedY = Number(hostBeforeMove.y) + delta.y;
      await page.getByRole("button", { name: `Move ${availableDirection}`, exact: true }).click();
      await waitForViewerLocked(page, `Move ${availableDirection} lock-in`);
      const lockedBanner = ((await page.locator("#room-state [data-action-banner] .action-banner-title").textContent()) || "").trim();
      assert(
        lockedBanner.includes("ACTION LOCKED"),
        "Move lock-in banner",
        `expected locked banner after lock-in, got ${JSON.stringify(lockedBanner)}`,
      );
      assert(
        (await page.locator("#room-state form#action-wait button").isDisabled()),
        "Move lock-in controls",
        "wait action stayed enabled after viewer locked in",
      );
      const peerWaited = await submitWaitAction(peer.page, primaryCode, "Peer wait action resolves host move");
      assert(peerWaited, "Peer wait action resolves host move", "peer was not alive to wait");
      await page.waitForFunction(
        ({ id, x, y }) => {
          const row = Array.from(
            document.querySelectorAll("#room-state [data-player-id][data-x][data-y][data-health]"),
          ).find((candidate) => candidate.getAttribute("data-player-id") === id);
          return row && Number(row.getAttribute("data-x")) === x && Number(row.getAttribute("data-y")) === y;
        },
        { id: hostID, x: expectedX, y: expectedY },
        { timeout },
      ).catch((error) => {
        throw new Error(`Move ${availableDirection}: host position did not update (${error.message})`);
      });
      await peer.page.waitForFunction(
        ({ id, x, y }) => {
          const row = Array.from(
            document.querySelectorAll("#room-state [data-player-id][data-x][data-y][data-health]"),
          ).find((candidate) => candidate.getAttribute("data-player-id") === id);
          return row && Number(row.getAttribute("data-x")) === x && Number(row.getAttribute("data-y")) === y;
        },
        { id: hostID, x: expectedX, y: expectedY },
        { timeout },
      ).catch((error) => {
        throw new Error(`Peer move SSE update: host position did not update (${error.message})`);
      });
      const afterMove = await visibleSnapshot(page);
      assertMapRenderSnapshot(afterMove, "Move host player");
      const movedHost = playerByID(afterMove, hostID);
      assert(
        Number(movedHost.x) === expectedX && Number(movedHost.y) === expectedY,
        "Move host player",
        `expected (${expectedX},${expectedY}), got (${movedHost.x},${movedHost.y})`,
      );
      const peerAfterMove = await visibleSnapshot(peer.page);
      assertMapRenderSnapshot(peerAfterMove, "Peer observes movement");
      assert(
        JSON.stringify(mapStructure(peerAfterMove)) === JSON.stringify(mapStructure(afterMove)),
        "Peer observes movement",
        `host and peer charted map or visible walls differ after movement: host=${JSON.stringify(mapStructure(afterMove))}, peer=${JSON.stringify(mapStructure(peerAfterMove))}`,
      );
      assert(
        JSON.stringify(markerPositions(peerAfterMove)) === JSON.stringify(markerPositions(afterMove)),
        "Peer observes movement",
        `host and peer map marker IDs/positions differ after movement: host=${JSON.stringify(markerPositions(afterMove))}, peer=${JSON.stringify(markerPositions(peerAfterMove))}`,
      );
      assertMarkersMatchRoster(afterMove, "Move host player");
      assertMarkersMatchRoster(peerAfterMove, "Peer observes movement");
      assert(
        afterMove.map.gridStyle === initialHost.map.gridStyle &&
          afterMove.map.cellCount === initialHost.map.cellCount &&
          afterMove.map.chartedCount > activeBeforeMove.map.chartedCount,
        "Move host player",
        `map charting or dimensions did not expand as expected: before=${activeBeforeMove.map.chartedCount}, after=${afterMove.map.chartedCount}, initialCells=${initialHost.map.cellCount}, afterCells=${afterMove.map.cellCount}`,
      );
      assert(
        afterMove.currentRoom !== activeBeforeMove.currentRoom,
        "Move host player",
        `current-room coordinate did not change after movement: ${JSON.stringify(afterMove.currentRoom)}`,
      );
      const afterWallKeys = new Set(afterMove.map.walls.map(wallKey));
      const missingWalls = initialHost.map.walls.filter((wall) => !afterWallKeys.has(wallKey(wall)));
      assert(
        missingWalls.length === 0,
        "Move host player",
        `previously visible SVG walls disappeared during movement: ${JSON.stringify(missingWalls)}`,
      );
      movement = {
        result: "moved",
        direction: availableDirection,
        from: playerStats(hostBeforeMove),
        to: playerStats(movedHost),
      };
      mark(`Host moved ${availableDirection}; peer SSE update observed position, matching charted map/walls, and markers`);
    } else {
      const response = await page.context().request.post(`${baseURL}/rooms/${primaryCode}/actions`, {
        form: { direction: "invalid-direction" },
        maxRedirects: 0,
      });
      assert(
        response.status() >= 400 && response.status() < 500,
        "Blocked-start invalid move check",
        `invalid direction returned ${response.status()}, expected client error`,
      );
      const afterRejectedMove = await apiSnapshot(page, primaryCode, "Read state after invalid move");
      assert(Boolean(afterRejectedMove), "Blocked-start invalid move check", "state fragment missing");
      assert(
        JSON.stringify(afterRejectedMove.players) === JSON.stringify(activeBeforeMove.players) &&
          JSON.stringify(afterRejectedMove.map) === JSON.stringify(activeBeforeMove.map) &&
          afterRejectedMove.status === activeBeforeMove.status,
        "Blocked-start invalid move check",
        "invalid direction changed player state, status, or map",
      );
      mark("No legal start move; invalid direction rejected without changing state");
    }

    // 5. Verify non-host action denial and stranger state privacy.
    const peerStart = await peer.page.context().request.post(`${baseURL}/rooms/${primaryCode}/start`, {
      maxRedirects: 0,
    });
    assert(peerStart.status() === 403, "Peer start authorization", `expected 403, got ${peerStart.status()}`);
    const stranger = await newIndependentPage();
    const strangerState = await stranger.page.context().request.get(`${baseURL}/rooms/${primaryCode}/state`, {
      maxRedirects: 0,
    });
    assert(strangerState.status() === 401, "Stranger state authorization", `expected 401, got ${strangerState.status()}`);
    const strangerBody = await strangerState.text();
    assert(
      !/id=["']room-state|data-player-id/.test(strangerBody) &&
        !strangerBody.includes(hostID) && !strangerBody.includes(scoutPlayer.id),
      "Stranger state privacy",
      "unauthorized state response disclosed room or player data",
    );
    mark("Peer start denied with 403; stranger room-state denied with 401 and no game data");

    // 6. Prove original browser renders host first, then revoke it through a new host session.
    await oldSession.page.goto(`${baseURL}/rooms/${primaryCode}`, {
      waitUntil: "domcontentloaded",
      timeout,
    });
    await waitForRoom(
      oldSession.page,
      { code: primaryCode, status: "active", playerCount: 2 },
      "Load original host browser",
    );
    const originalBrowserSnapshot = await visibleSnapshot(oldSession.page);
    assert(
      Boolean(playerByID(originalBrowserSnapshot, hostID)),
      "Load original host browser",
      "saved original session did not render host player",
    );
    assertSameStats(
      playerByID(originalBrowserSnapshot, hostID),
      movement.to,
      "Load original host browser",
    );
    assertMarkersMatchRoster(originalBrowserSnapshot, "Load original host browser");

    const beforeActiveReconnect = await visibleSnapshot(page);
    await page.context().clearCookies();
    const reconnectButton = await fillHomeJoin(page, ` ${primaryCode.toLowerCase()} `, " cAsSiAn ");
    await submitAndWaitForNavigation(page, reconnectButton, "Reconnect host in active room");
    await waitForRoom(page, { code: primaryCode, status: "active", playerCount: 2 }, "Reconnect host in active room");
    const reconnectedActive = await visibleSnapshot(page);
    const reconnectedHost = playerByID(reconnectedActive, hostID);
    assert(Boolean(reconnectedHost), "Reconnect active host", "original host player ID was not recovered");
    assertSameStats(reconnectedHost, movement.to, "Reconnect active host");
    assert(
      JSON.stringify(reconnectedActive.map) === JSON.stringify(beforeActiveReconnect.map) &&
        reconnectedActive.currentRoom === beforeActiveReconnect.currentRoom,
      "Reconnect active host",
      `map charting, walls, markers, or current room changed across reconnect: before=${JSON.stringify(beforeActiveReconnect.map)}, after=${JSON.stringify(reconnectedActive.map)}, beforeRoom=${JSON.stringify(beforeActiveReconnect.currentRoom)}, afterRoom=${JSON.stringify(reconnectedActive.currentRoom)}`,
    );
    assert(reconnectedActive.players.length === 2, "Reconnect active host", "reconnect duplicated a participant");
    const replacementCookies = await page.context().cookies(baseURL);
    const changedSessionCookie = replacementCookies.some((current) =>
      originalCookieValues.some((original) => original.name === current.name && original.value !== current.value),
    );
    assert(changedSessionCookie, "Reconnect active host", "new session cookie ID did not replace original value");
    const oldState = await oldSession.context.request.get(`${baseURL}/rooms/${primaryCode}/state`, {
      maxRedirects: 0,
    });
    assert(oldState.status() === 401, "Revoke previous host session", `old GET state returned ${oldState.status()}, expected 401`);
    const oldAction = await oldSession.context.request.post(`${baseURL}/rooms/${primaryCode}/actions`, {
      form: { direction: "north" },
      maxRedirects: 0,
    });
    assert(oldAction.status() === 401, "Revoke previous host session", `old POST action returned ${oldAction.status()}, expected 401`);

    const recoveryPath = `/rooms/${primaryCode}`;
    const oldSessionRecoveryForm = oldSession.page.locator(`form[action='${recoveryPath}/join']`);
    await oldSessionRecoveryForm.waitFor({ state: "visible", timeout });
    await oldSession.page.locator("#room-state").waitFor({ state: "detached", timeout });
    assert(
      (await oldSession.page.evaluate(() => window.location.pathname)) === recoveryPath,
      "Old browser recovery redirect",
      `expected ${recoveryPath}, got ${oldSession.page.url()}`,
    );
    assert(
      (await oldSession.page.getByRole("button", { name: "Join room", exact: true }).count()) > 0,
      "Old browser recovery UI",
      "join action is not available to the revoked session",
    );
    await waitForRoom(peer.page, { code: primaryCode, status: "active", playerCount: 2 }, "Old browser does not reclaim player");
    mark("Active original browser initially rendered host, then redirected to join form after takeover; no auto-rejoin");

    // 7. Reject a new player in active room; independently created room remains untouched.
    const activeJoinButton = await fillHomeJoin(stranger.page, primaryCode, "Newcomer");
    await submitAndWaitForNavigation(
      stranger.page,
      activeJoinButton,
      "Reject new player after game start",
    );
    const activeJoinAlert = stranger.page.getByRole("alert");
    await activeJoinAlert.waitFor({ state: "visible", timeout });
    await waitForRoom(page, { code: primaryCode, status: "active", playerCount: 2 }, "Reject new active-room player");
    const isolatedAfterJoin = await visibleSnapshot(isolated.page);
    assert(
      isolatedAfterJoin.status === "lobby" && isolatedAfterJoin.players.length === 1 &&
        isolatedAfterJoin.players[0].id === isolatedID &&
        JSON.stringify(isolatedAfterJoin.map) === JSON.stringify(isolatedInitial.map) &&
        JSON.stringify(playerStats(isolatedAfterJoin.players[0])) ===
          JSON.stringify(playerStats(isolatedInitial.players[0])),
      "Room isolation after active join rejection",
      "second room state changed unexpectedly",
    );
    mark("Active room rejected new username with visible error; roster stayed two and second room stayed isolated");

    // 8. Finish from host UI, verify peer SSE update, then reconnect into finished room.
    const hostBeforeFinish = playerByID(await visibleSnapshot(page), hostID);
    await page.getByRole("button", { name: "Finish game", exact: true }).click();
    await waitForRoom(page, { code: primaryCode, status: "finished", playerCount: 2 }, "Finish primary game");
    await waitForRoom(
      peer.page,
      { code: primaryCode, status: "finished", playerCount: 2 },
      "Peer observes finished game",
    );
    const beforeFinishedReconnect = await visibleSnapshot(page);
    await page.context().clearCookies();
    const finishedReconnectButton = await fillHomeJoin(page, primaryCode, "Cassian");
    await submitAndWaitForNavigation(page, finishedReconnectButton, "Reconnect host in finished room");
    await waitForRoom(
      page,
      { code: primaryCode, status: "finished", playerCount: 2 },
      "Reconnect host in finished room",
    );
    const finishedReconnect = await visibleSnapshot(page);
    const finishedHost = playerByID(finishedReconnect, hostID);
    assert(Boolean(finishedHost), "Reconnect finished host", "original host ID missing in finished room");
    assertSameStats(finishedHost, hostBeforeFinish, "Reconnect finished host");
    assert(
      JSON.stringify(finishedReconnect.map) === JSON.stringify(beforeFinishedReconnect.map) &&
        finishedReconnect.currentRoom === beforeFinishedReconnect.currentRoom,
      "Reconnect finished host",
      `finished room map charting, walls, markers, or current room changed across reconnect: before=${JSON.stringify(beforeFinishedReconnect.map)}, after=${JSON.stringify(finishedReconnect.map)}`,
    );
    mark("Peer observed finished status; host reconnected to finished room with same ID and stats");

    // 9. Explicitly abandon both players, verify host transfer, closed room, and unknown-code UI.
    const leaveHost = page.getByRole("button", { name: "Leave game", exact: true });
    const hostLeaveResponse = await submitAndWaitForNavigation(page, leaveHost, "Host explicitly leaves finished room");
    assert(hostLeaveResponse.status() < 400, "Host leaves room", `leave returned ${hostLeaveResponse.status()}`);
    await waitForRoom(peer.page, { code: primaryCode, status: "finished", playerCount: 1 }, "Peer observes host leave");
    const afterHostLeave = await visibleSnapshot(peer.page);
    assert(!afterHostLeave.players.some((player) => player.id === hostID), "Host leaves room", "host still present in roster");
    assert(
      !afterHostLeave.map.markers.some((marker) => marker.id === hostID),
      "Host leaves room",
      "host marker still present on map after leaving",
    );
    assertMarkersMatchRoster(afterHostLeave, "Host leaves room");
    const remainingPeer = afterHostLeave.players[0];
    assert(Boolean(remainingPeer) && /Host/.test(remainingPeer.text), "Host transfer", "remaining peer lacks host indicator");
    assert(
      (await peer.page.getByRole("button", { name: "Start game", exact: true }).count()) === 0 &&
        (await peer.page.getByRole("button", { name: "Finish game", exact: true }).count()) === 0,
      "Finished host transfer",
      "finished room unexpectedly shows Start or Finish action",
    );

    const leavePeer = peer.page.getByRole("button", { name: "Leave game", exact: true });
    await submitAndWaitForNavigation(peer.page, leavePeer, "Peer explicitly leaves room");
    const closedRoomState = await peer.page.context().request.get(`${baseURL}/rooms/${primaryCode}/state`, {
      maxRedirects: 0,
    });
    assert(closedRoomState.status() === 404, "Close empty room", `GET state returned ${closedRoomState.status()}, expected 404`);

    const unknownCode = "ZZZZZZ";
    assert(
      unknownCode !== primaryCode && unknownCode !== isolatedInitial.code,
      "Unknown code setup",
      "chosen unknown code collides with a created room",
    );
    await stranger.page.goto(baseURL, { waitUntil: "domcontentloaded", timeout });
    const unknownJoinForm = stranger.page.locator("form[action='/rooms/join']");
    await unknownJoinForm.locator("input[name='code']").fill(unknownCode);
    await unknownJoinForm.locator("input[name='username']").fill("Visitor");
    const unknownResponse = await submitAndWaitForNavigation(
      stranger.page,
      unknownJoinForm.getByRole("button", { name: "Join room", exact: true }),
      "Join unknown room code",
    );
    assert(unknownResponse.status() === 404, "Unknown room code", `form returned ${unknownResponse.status()}, expected 404`);
    const unknownAlert = stranger.page.getByRole("alert");
    await unknownAlert.waitFor({ state: "visible", timeout });
    assert(
      ((await unknownAlert.textContent()) || "").trim().length > 0,
      "Unknown room code",
      "404 response has no visible error message",
    );
    mark("Host transfer verified; final leave closed room with 404; unknown code showed visible 404 error");

    return {
      checks,
      roomCodes: { primary: primaryCode, isolated: isolatedInitial.code },
      hostPlayerID: hostID,
      movement,
    };
  } finally {
    await Promise.all(extraContexts.map((context) => context.close().catch(() => {})));
  }
}
