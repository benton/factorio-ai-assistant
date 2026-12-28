-- The remote interface table: function name -> handler(args) -> data.
local placement = require("fmcp.placement")
local chat = require("fmcp.chat")
local decon = require("fmcp.deconstruction")
local library = require("fmcp.library")
local machines = require("fmcp.machines")
local inspect = require("fmcp.inspect")
local trains = require("fmcp.trains")
local tags = require("fmcp.tags")
local circuits = require("fmcp.circuits")
local electric = require("fmcp.electric")
return {
  get_summary = require("fmcp.summary").get_summary,
  get_stats = require("fmcp.stats").get_stats,
  get_version = require("fmcp.version").get_version,
  find_entities = require("fmcp.entities").find_entities,
  get_inventory = require("fmcp.inventory").get_inventory,
  dry_run = require("fmcp.dry_run").dry_run,
  put_in_cursor = require("fmcp.cursor").put_in_cursor,
  export_blueprint = require("fmcp.export").export_blueprint,
  place_blueprint = placement.place_blueprint,
  clear_placement = placement.clear_placement,
  poll_chat = chat.poll_chat,
  say = chat.say,
  mark_for_deconstruction = decon.mark_for_deconstruction,
  cancel_deconstruction = decon.cancel_deconstruction,
  list_game_blueprints = library.list_game_blueprints,
  inspect_game_blueprints = library.inspect_game_blueprints,
  machine_status = machines.machine_status,
  inspect_entities = inspect.inspect_entities,
  get_selected = inspect.get_selected,
  list_trains = trains.list_trains,
  list_train_stops = trains.list_train_stops,
  list_map_tags = tags.list_map_tags,
  trace_circuit_network = circuits.trace_circuit_network,
  list_electric_networks = electric.list_electric_networks,
}
