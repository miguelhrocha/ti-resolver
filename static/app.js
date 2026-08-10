// Client behaviour for the battle form and the result log.
//
// Everything here is delegated from the document rather than bound to elements. htmx
// replaces the unit rows whenever a faction changes, and replaces the whole result
// section on every resolve, so any handler attached to those nodes would die with them.
// Delegation means swapped content needs no re-initialisation at all.
'use strict';

(() => {
  const all = (selector, root = document) => Array.from(root.querySelectorAll(selector));
  const MAX_COUNT = 99;

  // ---------------------------------------------------------------- fleet counts

  // A row's capacity depends on whether its upgrade is ticked, and ticking it does not
  // re-render the row, so the level II value travels with the row and is picked here.
  const capacityOf = (box) => {
    const unit = box.closest('.unit');
    const upgraded = unit?.querySelector('input[type="checkbox"][name*="_upgrade_"]')?.checked;
    const key = upgraded ? 'capacityUpgraded' : 'capacity';
    return Number.parseInt(box.dataset[key], 10) || 0;
  };

  // Ground forces standing on a planet are exempt from capacity, and the defender's are
  // on the planet whenever one is in play: an invasion, a Planetary Shield, or a
  // defending PDS. This mirrors the engine's own rule so the readout agrees with the
  // result, rather than warning about a garrison that is never at risk.
  const garrisoned = (fleet) => {
    if (fleet.dataset.side !== 'defender') return false;
    if (document.querySelector('input[name="invade"]')?.checked) return true;
    if (document.querySelector('input[name="planetary_shield"]')?.checked) return true;
    const pds = fleet.querySelector('input.count[name$="_pds"]');
    return (Number.parseInt(pds?.value, 10) || 0) > 0;
  };

  // Fighter II reads "fighters in excess of your ships' capacity count against your fleet
  // pool", so upgraded fighters are never removed for want of a berth. They are dropped
  // from the carried count here for the same reason the engine drops them: warning about
  // ships that are in no danger would be worse than saying nothing.
  const fightersFly = (fleet) =>
    fleet.querySelector('input[type="checkbox"][name$="_upgrade_fighter"]')?.checked === true;

  const isFighter = (box) => box.name.endsWith('_fighter');

  // Recount a fleet and light up the rows that have units in them.
  const tally = (fleet) => {
    let ships = 0;
    let ground = 0;
    let capacity = 0;
    let carried = 0;
    const flying = fightersFly(fleet);
    const onlyFighters = garrisoned(fleet);
    for (const box of all('input.count', fleet)) {
      const amount = Number.parseInt(box.value, 10) || 0;
      box.closest('.unit')?.classList.toggle('active', amount > 0);
      if (amount <= 0) continue;
      if (box.dataset.group === 'ship') {
        ships += amount;
      } else {
        ground += amount;
      }
      capacity += capacityOf(box) * amount;
      if (!box.dataset.carried) continue;
      if (flying && isFighter(box)) continue;
      // A defender's garrison stands on the planet, so only what is left overhead needs
      // room. With Fighter II that is nothing at all.
      if (onlyFighters && !isFighter(box)) continue;
      carried += amount;
    }

    const prefix = fleet.dataset.side;
    const shipCell = document.getElementById(`${prefix}-tally-ships`);
    const groundCell = document.getElementById(`${prefix}-tally-ground`);
    if (shipCell) shipCell.textContent = ships;
    if (groundCell) groundCell.textContent = ground;
    showCapacity(document.getElementById(`${prefix}-tally-capacity`), carried, capacity, flying);
  };

  // The readout only earns its place once something is aboard. An over-capacity fleet is
  // called out here because the engine would otherwise remove the excess after the space
  // combat, which reads as units vanishing.
  const showCapacity = (cell, carried, capacity, flying) => {
    if (!cell) return;
    if (carried === 0 && capacity === 0) {
      cell.hidden = true;
      return;
    }
    cell.hidden = false;
    const over = carried > capacity;
    cell.classList.toggle('over', over);
    cell.textContent = over
      ? `⚠ carrying ${carried} / capacity ${capacity}`
      : `carrying ${carried} / capacity ${capacity}`;
    const pool = flying
      ? ' Fighter II lets fighters exceed capacity, so they are counted against your fleet pool instead of this total.'
      : ' Fighters and ground forces share one pool of capacity.';
    cell.title = over
      ? `${carried - capacity} unit(s) would be removed after space combat: this fleet cannot carry them.${pool}`
      : pool.trim();
  };

  const tallyAll = () => all('.fleet').forEach(tally);

  const step = (button) => {
    const field = button.parentElement.querySelector('input.count');
    if (!field) return;
    const from = Number.parseInt(field.value, 10) || 0;
    const by = Number.parseInt(button.dataset.step, 10) || 0;
    field.value = Math.min(MAX_COUNT, Math.max(0, from + by));
    tally(button.closest('.fleet'));
  };

  const clearCounts = (fleet) => {
    all('input.count', fleet).forEach((box) => { box.value = '0'; });
    tally(fleet);
  };

  // ---------------------------------------------------------------- faction picker

  const closeCombo = (combo) => {
    combo.classList.remove('open');
    combo.querySelector('.combo-trigger')?.setAttribute('aria-expanded', 'false');
  };

  const filterFactions = (search) => {
    const combo = search.closest('.combo');
    const query = search.value.toLowerCase().trim();
    let visible = 0;
    for (const option of all('.combo-option', combo)) {
      const matched = option.dataset.search.includes(query);
      option.classList.toggle('hidden', !matched);
      if (matched) visible++;
    }
    combo.querySelector('.combo-empty')?.classList.toggle('hidden', visible > 0);
  };

  const openCombo = (combo) => {
    combo.classList.add('open');
    combo.querySelector('.combo-trigger')?.setAttribute('aria-expanded', 'true');
    const search = combo.querySelector('.combo-search input');
    if (!search) return;
    search.value = '';
    filterFactions(search);
    search.focus();
  };

  // Choosing a faction updates the trigger in place and then fires the event htmx is
  // listening for, which re-renders the unit rows with that faction's profiles.
  const chooseFaction = (option) => {
    const combo = option.closest('.combo');
    const prefix = combo.dataset.prefix;
    const value = document.getElementById(`${prefix}-faction-value`);
    const label = document.getElementById(`${prefix}-faction-label`);
    const glyph = document.getElementById(`${prefix}-faction-glyph`);
    const image = document.getElementById(`${prefix}-faction-img`);
    const svg = document.getElementById(`${prefix}-faction-svg`);

    if (label) label.textContent = option.dataset.label;
    glyph?.setAttribute('href', option.dataset.icon);
    // A faction only has an image when the operator supplied artwork for it; otherwise
    // the built-in sprite glyph stays visible.
    const artwork = option.dataset.img;
    if (artwork) image?.setAttribute('src', artwork);
    image?.classList.toggle('hidden', !artwork);
    svg?.classList.toggle('hidden', Boolean(artwork));

    closeCombo(combo);
    if (!value) return;
    value.value = option.dataset.value;
    value.dispatchEvent(new CustomEvent('factionchange', { bubbles: true }));
  };

  // ---------------------------------------------------------------- casualty order

  const writeCasualtyOrder = (list) => {
    const order = all('.casualty-item', list).map((item) => item.dataset.unit);
    const field = document.getElementById(`${list.dataset.prefix}-casualty-order`);
    if (field) field.value = order.join(',');
  };

  const moveCasualty = (button) => {
    const item = button.closest('.casualty-item');
    const list = item.parentElement;
    if (button.dataset.move === 'up') {
      const earlier = item.previousElementSibling;
      if (earlier) list.insertBefore(item, earlier);
    } else {
      const later = item.nextElementSibling;
      if (later) list.insertBefore(later, item);
    }
    writeCasualtyOrder(list);
  };

  const resetCasualtyOrder = (list) => {
    for (const unit of list.dataset.default.split(',')) {
      const item = list.querySelector(`[data-unit="${unit}"]`);
      if (item) list.appendChild(item);
    }
    writeCasualtyOrder(list);
  };

  // Dragging uses pointer events rather than the HTML5 drag-and-drop API, which iOS
  // Safari does not implement at all. Pointer events cover mouse, touch and pen with
  // one code path. The arrow buttons remain the keyboard-accessible way to reorder.
  //
  // The whole row is a drag target, which on a touch screen collides with scrolling:
  // dragging a row down and scrolling the page down are the same gesture. So a touch
  // has to hold the row still before it is picked up, the way list reordering works
  // natively on both phone platforms. A mouse has no such conflict and picks the row up
  // as soon as it moves. The grip is still an immediate handle for either input.
  let drag = null;
  let pending = null;
  let swallowClick = false;

  const HOLD_MS = 220;
  const SLOP_PX = 8;

  // The item's top edge if it were not translated, which moves every time the drag
  // reorders the list underneath it.
  const restingTop = (item) => {
    const translated = item.style.transform;
    item.style.transform = '';
    const top = item.getBoundingClientRect().top;
    item.style.transform = translated;
    return top;
  };

  const clearPending = () => {
    if (!pending) return;
    clearTimeout(pending.timer);
    pending.item.classList.remove('holding');
    pending = null;
  };

  const startDrag = (item, clientY, pointerId) => {
    const list = item.parentElement;
    drag = {
      item,
      list,
      pointerId,
      grabOffset: clientY - item.getBoundingClientRect().top,
      moved: false,
    };
    drag.home = restingTop(item);
    item.setPointerCapture?.(pointerId);
    item.classList.add('dragging');
    list.classList.add('reordering');
  };

  // Promotes a press that has proved itself into a real drag, grabbing the row at the
  // point it was first pressed so it does not jump under the pointer.
  const liftPending = () => {
    const { item, pressY, pointerId, timer } = pending;
    clearPending();
    // Confirms the hold was recognised, since on a touch screen there is no cursor to
    // change shape. Desktop browsers ignore this and do not need it.
    if (timer) navigator.vibrate?.(8);
    startDrag(item, pressY, pointerId);
  };

  const moveDrag = (event) => {
    const { item, list } = drag;
    const others = all('.casualty-item', list).filter((other) => other !== item);
    const before = others.find((other) => {
      const box = other.getBoundingClientRect();
      return event.clientY < box.top + box.height / 2;
    });

    const landing = before ?? null;
    if (landing !== item.nextElementSibling) {
      list.insertBefore(item, landing);
      // The reorder shifted the item's resting place, so rebase the offset to keep it
      // sitting under the pointer instead of jumping.
      drag.home = restingTop(item);
    }
    item.style.transform = `translateY(${event.clientY - drag.grabOffset - drag.home}px)`;
    drag.moved = true;
  };

  const endDrag = () => {
    const { item, list } = drag;
    item.style.transform = '';
    item.classList.remove('dragging');
    list.classList.remove('reordering');
    item.releasePointerCapture?.(drag.pointerId);
    // A drag that finishes over an arrow button must not also click it and move the row
    // a second time. Chrome happens to be safe already, retargeting the click to the
    // common ancestor of the press and the release, but that is not something to rely
    // on across engines, and a stale flag is cleared by the next press either way.
    swallowClick = drag.moved;
    writeCasualtyOrder(list);
    drag = null;
  };

  // ---------------------------------------------------------------- result log

  const replaySeed = (button) => {
    const seed = document.getElementById('seed');
    if (!seed) return;
    seed.value = button.dataset.seed;
    seed.scrollIntoView({ behavior: 'smooth', block: 'center' });
    button.textContent = 'Seed loaded';
    setTimeout(() => { button.textContent = 'Replay this battle'; }, 2000);
  };

  const setPhases = (button, open) => {
    all('details.phase', button.closest('article')).forEach((phase) => { phase.open = open; });
  };

  // ---------------------------------------------------------------- wiring

  document.addEventListener('click', (event) => {
    const target = event.target;

    const stepper = target.closest('.step');
    if (stepper) return step(stepper);

    const option = target.closest('.combo-option');
    if (option) return chooseFaction(option);

    const trigger = target.closest('.combo-trigger');
    if (trigger) {
      const combo = trigger.closest('.combo');
      return combo.classList.contains('open') ? closeCombo(combo) : openCombo(combo);
    }

    const mover = target.closest('[data-move]');
    if (mover) return moveCasualty(mover);

    const action = target.closest('[data-action]');
    if (action) {
      switch (action.dataset.action) {
        case 'clear-counts':
          return clearCounts(action.closest('.fleet'));
        case 'reset-casualties':
          return resetCasualtyOrder(document.getElementById(action.dataset.list));
        case 'collapse-phases':
          return setPhases(action, false);
        case 'expand-phases':
          return setPhases(action, true);
      }
    }

    const replay = target.closest('.seed-replay');
    if (replay) return replaySeed(replay);

    // Anything else closes an open picker, which is what a click outside means.
    all('.combo.open').forEach((combo) => {
      if (!combo.contains(target)) closeCombo(combo);
    });
  });

  document.addEventListener('input', (event) => {
    const target = event.target;
    if (target.matches('input.count')) {
      tally(target.closest('.fleet'));
    } else if (target.matches('.combo-search input')) {
      filterFactions(target);
    }
  });

  // Ticking an upgrade changes what a ship can carry, and the invasion and Planetary
  // Shield boxes decide whether the defending troops are on the planet or in space.
  // None of these re-render the rows, so the readout has to be recomputed here.
  document.addEventListener('change', (event) => {
    const target = event.target;
    if (target.matches('input[name="invade"], input[name="planetary_shield"]')) {
      tallyAll();
    } else if (target.matches('input[type="checkbox"][name*="_upgrade_"]')) {
      const fleet = target.closest('.fleet');
      if (fleet) tally(fleet);
    }
  });

  document.addEventListener('keydown', (event) => {
    if (!event.target.matches('.combo-search input')) return;
    if (event.key === 'Enter') {
      // The picker is inside the form, so Enter would otherwise resolve the battle.
      event.preventDefault();
    } else if (event.key === 'Escape') {
      const combo = event.target.closest('.combo');
      closeCombo(combo);
      combo.querySelector('.combo-trigger')?.focus();
    }
  });

  // A field still showing 0 should be replaced by whatever is typed next.
  document.addEventListener('focusin', (event) => {
    if (event.target.matches('input.count') && event.target.value === '0') {
      event.target.select();
    }
  });

  // Swapped-in unit rows arrive with their counts already filled by the server.
  document.addEventListener('htmx:afterSwap', (event) => {
    const fleet = event.target.closest?.('.fleet');
    if (fleet) tally(fleet);

    // The form is taller than most screens, so a resolved battle would otherwise land
    // off screen and look as though nothing had happened.
    if (event.target.id === 'battle-result') {
      const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
      event.target.scrollIntoView({ behavior: calm ? 'auto' : 'smooth', block: 'start' });
    }
  });

  document.addEventListener('pointerdown', (event) => {
    swallowClick = false;
    // Secondary buttons should not start a drag.
    if (drag || pending || event.button !== 0) return;
    const item = event.target.closest?.('.casualty-item');
    if (!item) return;

    // The arrow buttons win over the drag. They are the precise way to nudge a row by
    // one place and the only way to reorder from the keyboard, so a press that lands on
    // one is never reinterpreted as the start of a drag.
    if (event.target.closest('button, a, input, select, textarea')) return;

    if (event.target.closest('[data-grip]')) {
      startDrag(item, event.clientY, event.pointerId);
      // Stops the page scrolling under the finger while a drag is in progress.
      event.preventDefault();
      return;
    }

    pending = {
      item,
      pointerId: event.pointerId,
      pressX: event.clientX,
      pressY: event.clientY,
      timer: event.pointerType === 'touch' ? setTimeout(liftPending, HOLD_MS) : 0,
    };
    if (pending.timer) item.classList.add('holding');
  });

  document.addEventListener('pointermove', (event) => {
    if (drag) {
      moveDrag(event);
      return;
    }
    if (!pending || event.pointerId !== pending.pointerId) return;

    const strayed = Math.abs(event.clientY - pending.pressY) > SLOP_PX
      || Math.abs(event.clientX - pending.pressX) > SLOP_PX;
    if (!strayed) return;
    if (pending.timer) {
      // Moving before the hold is up means the gesture was a scroll all along.
      clearPending();
      return;
    }
    liftPending();
    moveDrag(event);
  });

  document.addEventListener('pointerup', () => {
    clearPending();
    if (drag) endDrag();
  });

  document.addEventListener('pointercancel', () => {
    clearPending();
    if (drag) endDrag();
  });

  // Once a row has been picked up the page must not scroll out from under it.
  // touch-action cannot express this on its own, because the row has to stay scrollable
  // right up until the hold completes.
  document.addEventListener('touchmove', (event) => {
    if (drag) event.preventDefault();
  }, { passive: false });

  // Capture phase, so this runs before the delegated click handlers below it.
  document.addEventListener('click', (event) => {
    if (!swallowClick) return;
    swallowClick = false;
    if (!event.target.closest?.('.casualty-item')) return;
    event.preventDefault();
    event.stopPropagation();
  }, true);

  tallyAll();
})();
