return {
  -- loaded as a mod with Space Age: the game reports the mod's version
  ok_mod = function()
    script.active_mods = { base = "2.0.55", ["space-age"] = "2.0.55", ["factorio-ai-assistant"] = "0.1.0" }
  end,
  -- embedded soft-mod: no factorio-ai-assistant in active_mods, the built-in constant is used
  ok_softmod = function()
    script.active_mods = { base = "2.0.55" }
  end,
  ok_mod_newer = function()
    script.active_mods = { base = "2.0.60", ["factorio-ai-assistant"] = "0.2.0" }
  end,
}
