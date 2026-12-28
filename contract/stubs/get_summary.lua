local C = require("common")
return {
  ok_current_surface = function()
    local nauvis = { name = "nauvis", find_entities_filtered = function(f)
      assert(f.type == "electric-pole")
      return {
        { electric_network_id = 7, electric_network_statistics = C.stats({ ["assembling-machine-1"] = 1500 }, { ["steam-engine"] = 2000 }) },
        { electric_network_id = 7, electric_network_statistics = C.stats({}, {}) },
        { electric_network_id = 3, electric_network_statistics = C.stats({}, { ["solar-panel"] = 500 }) },
      }
    end }
    local force = { current_research = { name = "automation" }, research_progress = 0.5,
      research_queue = { { name = "automation" }, { name = "logistics" } },
      get_item_production_statistics = function(s)
        assert(s == nauvis)
        return C.stats({ ["iron-plate"] = 60, ["copper-plate"] = 30, ["iron-gear-wheel"] = 10 }, { ["iron-plate"] = 20 })
      end }
    C.game({ C.player{ surface = nauvis, force = force } }, { nauvis = nauvis })
  end,
  ok_named_surface = function()
    local nauvis = { name = "nauvis" }
    local vulcanus = { name = "vulcanus", find_entities_filtered = function() return {} end }
    local force = { research_progress = 0, research_queue = {},
      get_item_production_statistics = function(s) assert(s == vulcanus) return C.stats({}, {}) end }
    C.game({ C.player{ surface = nauvis, force = force } }, { nauvis = nauvis, vulcanus = vulcanus })
  end,
  player_not_found = function() C.game({}) end,
}
