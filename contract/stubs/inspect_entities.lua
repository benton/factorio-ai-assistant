local I = require("inspect_common")

local function assembler(o)
  local e = I.machine({ unit_number = 1, name = "assembling-machine-2", type = "assembling-machine", status = 1,
    position = { x = 2, y = 2 }, health = o.health or 300, max_health = 350, quality = { name = "normal" },
    crafting_progress = 0.5, products_finished = 12, electric_network_id = 3,
    is_connected_to_electric_network = function() return true end,
    invs = { { "crafter_input", I.inventory({ ["iron-plate"] = 4 }) }, { "crafter_output", I.inventory({}) } },
    nets = { [1] = { network_id = 7, signals = {
      { signal = { name = "iron-plate" }, count = 4 },
      { signal = { type = "virtual", name = "signal-A" }, count = 1 } } } },
  }, "iron-gear-wheel", "rare")
  return e
end

local function chest()
  return I.chest({ unit_number = 2, name = "iron-chest", type = "container", position = { x = 6, y = 2 } })
end

local function wagon()
  return I.entity({ unit_number = 3, name = "cargo-wagon", type = "cargo-wagon", position = { x = 10, y = 2 },
    train = { id = 9, state = defines.train_state.wait_station } })
end

local function targets() I.world({ assembler({}), chest(), wagon() }) end

-- settings_world: one entity of each configured kind, in live API shapes.
local function settings_world()
  local sig = function(n, t) return { type = t, name = n } end
  local decider = I.entity({ unit_number = 11, name = "decider-combinator", type = "decider-combinator", position = { x = 2, y = 6 } })
  decider.get_control_behavior = function() return { parameters = {
    conditions = { { first_signal = sig("signal-each", "virtual"), constant = 80 } },
    outputs = { { signal = sig("signal-each", "virtual"), copy_count_from_input = false } } } } end
  local ins = I.entity({ unit_number = 12, name = "bulk-inserter", type = "inserter", position = { x = 4, y = 6 },
    use_filters = true, inserter_filter_mode = "whitelist", filter_slot_count = 5 })
  ins.get_filter = function(i) if i == 1 then return { name = "pentapod-egg", quality = "normal", comparator = "=" } end end
  ins.get_control_behavior = function() return { circuit_enable_disable = true,
    circuit_condition = { first_signal = sig("pentapod-egg"), constant = 50, comparator = ">" } } end
  local asm = I.machine({ unit_number = 13, name = "assembling-machine-3", type = "assembling-machine", position = { x = 2, y = 2 } },
    "copper-cable", "rare")
  asm.get_module_inventory = function() return { get_contents = function()
    return { { name = "productivity-module-2", count = 4, quality = "normal" } } end } end
  local section = function(filters) return { group = "", active = true, filters_count = #filters + 1,
    get_slot = function(j) return filters[j] or {} end } end
  local const = I.entity({ unit_number = 14, name = "constant-combinator", type = "constant-combinator", position = { x = 6, y = 6 } })
  const.get_control_behavior = function() return { sections_count = 1, get_section = function()
    return section({ { value = { type = "item", name = "iron-plate", quality = "rare" }, min = 50, import_from = { name = "nauvis" } } })
  end } end
  local chest = I.entity({ unit_number = 15, name = "requester-chest", type = "logistic-container", position = { x = 8, y = 6 } })
  chest.get_requester_point = function() return { sections_count = 1, get_section = function()
    return section({ { value = { type = "item", name = "nutrients", quality = "normal" }, min = 50, import_from = "gleba" } })
  end } end
  chest.get_control_behavior = function() return { circuit_condition_enabled = true,
    circuit_condition = { first_signal = sig("nutrients"), constant = 20, comparator = "<" } } end
  I.world({ decider, ins, asm, const, chest })
end

return {
  ok_settings = settings_world,
  ok_targets_all_facets = targets,
  ok_include_subset = function() I.world({ assembler({ health = 350 }) }) end,
  ok_area = function()
    I.world({
      I.entity({ unit_number = 1, name = "assembling-machine-2", type = "assembling-machine", status = 1, position = { x = 2, y = 2 } }),
      I.entity({ unit_number = 2, name = "assembling-machine-2", type = "assembling-machine", status = 2, position = { x = 6, y = 2 } }),
      I.entity({ unit_number = 3, name = "assembling-machine-2", type = "assembling-machine", status = 1, position = { x = 10, y = 2 } }),
      I.entity({ unit_number = 4, name = "assembling-machine-2", type = "assembling-machine", status = 1, position = { x = 14, y = 2 }, enemy = true }),
      I.entity({ unit_number = 5, name = "assembling-machine-2", type = "assembling-machine", status = 1, position = { x = 40, y = 2 } }),
    })
  end,
  ok_not_found_not_visible = function()
    I.world({
      I.entity({ unit_number = 1, name = "assembling-machine-2", type = "assembling-machine", status = 1, position = { x = 2, y = 2 } }),
      I.entity({ unit_number = 2, name = "lab", type = "lab", status = 1, position = { x = 40, y = 2 } }),
    })
  end,
  ok_other_force = function()
    I.world({ I.entity({ unit_number = 1, name = "gun-turret", type = "ammo-turret", position = { x = 2, y = 2 }, enemy = true }) })
  end,
  ok_unnamed_inventory = function()
    I.world({ I.entity({ unit_number = 1, name = "wooden-chest", type = "container", position = { x = 2, y = 2 },
      invs = { { nil, I.inventory({ ["wood"] = 3 }) } } }) })
  end,
  ok_combinator_connectors = function()
    I.world({ I.entity({ unit_number = 1, name = "arithmetic-combinator", type = "arithmetic-combinator",
      position = { x = 2, y = 2 }, nets = {
        [1] = { network_id = 11, signals = { { signal = { name = "copper-plate" }, count = 5 } } },
        [4] = { network_id = 12 },
      } }) })
  end,
  ok_chest_circuit = function()
    local c = I.chest({ unit_number = 1, name = "iron-chest", type = "container", position = { x = 2, y = 2 },
      nets = { [2] = { network_id = 21, signals = { { signal = { name = "iron-plate" }, count = 100 } } } } })
    I.world({ c })
  end,
  ok_shared_network = function()
    local nets = function() return { [1] = { network_id = 21, signals = { { signal = { name = "iron-plate" }, count = 100 } } },
      [2] = { network_id = 21, signals = { { signal = { name = "iron-plate" }, count = 100 } } } } end
    I.world({
      I.chest({ unit_number = 1, name = "iron-chest", type = "container", position = { x = 2, y = 2 }, nets = nets() }),
      I.chest({ unit_number = 2, name = "iron-chest", type = "container", position = { x = 6, y = 2 }, nets = nets() }),
    })
  end,
  ok_networks_capped = function()
    local list = {}
    for i = 1, 21 do
      list[i] = I.entity({ unit_number = i, name = "iron-chest", type = "container", position = { x = i, y = 2 },
        nets = { [1] = { network_id = 100 + i, signals = { { signal = { name = "iron-plate" }, count = i } } } } })
    end
    I.world(list)
  end,
  -- 7 x 200 + 100 keys spend 1500 exactly; the next inventories lose all their keys.
  ok_budget_exhausted = function()
    local sizes, list = { 200, 200, 200, 200, 200, 200, 200, 100, 5, 5 }, {}
    for i, n in ipairs(sizes) do
      local items = {}
      for k = 1, n do items[string.format("item-%03d", k)] = 1 end
      list[i] = I.entity({ unit_number = i, name = "iron-chest", type = "container", position = { x = i, y = 2 },
        invs = { { "chest", I.inventory(items, { slots = 32, bar = 33, free = 0 }) } } })
    end
    I.world(list)
  end,
  ok_pole_circuit_only = function()
    I.world({ I.entity({ unit_number = 1, name = "medium-electric-pole", type = "electric-pole", position = { x = 2, y = 2 },
      electric_network_id = 3, nets = { [1] = { network_id = 31 }, [5] = { network_id = 99 } } }) })
  end,
  ok_full_chest_empty_buffer = function()
    I.world({
      I.entity({ unit_number = 1, name = "iron-chest", type = "container", position = { x = 2, y = 2 },
        invs = { { "chest", I.inventory({ ["iron-plate"] = 3200 }, { slots = 32, bar = 33, free = 0 }) } } }),
      I.entity({ unit_number = 2, name = "accumulator", type = "accumulator", position = { x = 6, y = 2 },
        electric_network_id = 3, electric_buffer_size = 5000000, energy = 0,
        is_connected_to_electric_network = function() return true end }),
    })
  end,
  ok_fluids = function()
    I.world({ I.entity({ unit_number = 1, name = "storage-tank", type = "storage-tank", position = { x = 2, y = 2 },
      get_fluid_contents = function() return { water = 1200.5 } end }) })
  end,
  too_many_targets = function() I.world({}) end,
  bad_facet = function() I.world({}) end,
  bad_request = function() I.world({}) end,
  player_not_found = function() I.world({}); game.get_player = function() return nil end end,
}
