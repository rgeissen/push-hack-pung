-- reaper-pung.lua: a Pung instrument in Reaper on a Linux computer (docs/PUNG-LINUX.md, "Hosts"), driven with no
-- hand: given to Reaper as it starts (`reaper -newinst -nosplash reaper-pung.lua`).
--
--   PUNG_REAPER=make   a track with the instrument, a chord, Timbre (or the first control) at 0.83, rendered offline
--                      to $PUNG_OUT/render.wav, saved as $PUNG_OUT/pung.rpp
--   PUNG_REAPER=open   the saved project opened again: what that control says now (state restored by the host);
--                      PUNG_HOLD=<s> keeps it open that much longer
--   PUNG_REAPER=play   the saved project opened and played from the start for three seconds, in real time
--   PUNG_REAPER=show   the saved project opened and the instrument's own window shown, floating, for PUNG_HOLD seconds;
--                      PUNG_LATCH=1 plays meanwhile with the track in latch, and says what automation was written
--
-- PUNG_CLASS names the instrument ("Braids"), PUNG_NOTES the notes played ("48 55 60 64"). Everything said goes to $PUNG_OUT/log.txt; Reaper quits at the end.
-- (A script given at start waits two seconds before it builds: Reaper's own start replaces the project before that.)
local out = os.getenv("PUNG_OUT") or "/tmp/reaper-pung"
local class = os.getenv("PUNG_CLASS") or "Braids"
local mode = os.getenv("PUNG_REAPER") or "make"
local hold = tonumber(os.getenv("PUNG_HOLD") or "0") -- (seconds the opened project stays, for a look from outside)
local t0 = reaper.time_precise()
local stage = 0

local function log(s)
  local f = io.open(out .. "/log.txt", "a")
  f:write(string.format("%.1f %s\n", reaper.time_precise() - t0, s))
  f:close()
end

-- audio: what Reaper plays through, and started where it is not (a background Reaper may close its device): a host
-- learns a restored state's values from what the instrument reports while it plays
local function audio(why)
  local _, mode = reaper.GetAudioDeviceInfo("MODE", "")
  local _, dev = reaper.GetAudioDeviceInfo("IDENT_OUT", "")
  local _, rate = reaper.GetAudioDeviceInfo("SRATE", "")
  local _, bsize = reaper.GetAudioDeviceInfo("BSIZE", "")
  log(string.format("audio %s: running %d, %s %s, %s Hz, %s frames", why, reaper.Audio_IsRunning(), mode, dev, rate, bsize))
end

local function control(tr, fx)
  local n = reaper.TrackFX_GetNumParams(tr, fx)
  for i = 0, n - 1 do
    local _, name = reaper.TrackFX_GetParamName(tr, fx, i, "")
    if name == "Timbre" then return i, name end
  end
  local _, name = reaper.TrackFX_GetParamName(tr, fx, 0, "")
  return 0, name
end

local function make()
  reaper.InsertTrackAtIndex(0, true)
  local tr = reaper.GetTrack(0, 0)
  local fx = reaper.TrackFX_AddByName(tr, class .. " (Pung)", false, -1)
  if fx < 0 then
    log("NO FX: " .. class .. " (Pung) is not in Reaper's list")
    return false
  end
  local _, name = reaper.TrackFX_GetFXName(tr, fx, "")
  log("fx " .. name .. ", " .. reaper.TrackFX_GetNumParams(tr, fx) .. " parameters")
  local i, pname = control(tr, fx)
  reaper.TrackFX_SetParamNormalized(tr, fx, i, 0.83)
  log(string.format("set %s = %.2f", pname, reaper.TrackFX_GetParamNormalized(tr, fx, i)))
  local item = reaper.CreateNewMIDIItemInProj(tr, 0, 2.5, false)
  local take = reaper.GetActiveTake(item)
  local stop = reaper.MIDI_GetPPQPosFromProjTime(take, 2.0)
  local notes = {}
  for n in (os.getenv("PUNG_NOTES") or "48 55 60 64"):gmatch("%d+") do notes[#notes + 1] = tonumber(n) end
  for _, n in ipairs(notes) do
    reaper.MIDI_InsertNote(take, false, false, 0, stop, 0, n, 110, true)
  end
  reaper.MIDI_Sort(take)
  reaper.GetSetProjectInfo_String(0, "RENDER_FILE", out, true)
  reaper.GetSetProjectInfo_String(0, "RENDER_PATTERN", "render", true)
  reaper.GetSetProjectInfo(0, "RENDER_BOUNDSFLAG", 1, true) -- (the whole project)
  reaper.GetSetProjectInfo(0, "RENDER_SRATE", 48000, true)
  reaper.GetSetProjectInfo(0, "RENDER_CHANNELS", 2, true)
  reaper.GetSetProjectInfo_String(0, "RENDER_FORMAT", "evaw", true) -- (WAV)
  return true
end

local function step()
  local t = reaper.time_precise() - t0
  if stage == 0 and t > 2 then
    audio("at the start")
    if reaper.Audio_IsRunning() == 0 then
      reaper.Audio_Init()
      audio("started")
    end
    if mode == "open" or mode == "play" or mode == "show" then
      reaper.Main_openProject("noprompt:" .. out .. "/pung.rpp")
      stage = mode == "play" and 20 or mode == "show" and 30 or 10
    elseif make() then
      stage = 1
    else
      stage = 99
    end
  elseif stage == 1 and t > 5 then
    reaper.Main_OnCommand(42230, 0) -- render, with the settings above, and close the window
    log("rendered")
    reaper.Main_SaveProjectEx(0, out .. "/pung.rpp", 0)
    log("saved")
    stage = 99
  elseif stage == 10 and t > 6 + hold then
    local tr = reaper.GetTrack(0, 0)
    if not tr then
      log("NO TRACK in the opened project")
    else
      local _, name = reaper.TrackFX_GetFXName(tr, 0, "")
      local i, pname = control(tr, 0)
      log(string.format("opened: %s, %s = %.2f", name, pname, reaper.TrackFX_GetParamNormalized(tr, 0, i)))
    end
    stage = 99
  elseif stage == 20 and t > 4 then
    reaper.SetEditCurPos(0, false, false)
    reaper.OnPlayButton()
    log("playing")
    stage = 21
  elseif stage == 21 and t > 7 then
    reaper.OnStopButton()
    log("stopped")
    stage = 99
  elseif stage == 30 and t > 4 then
    local tr = reaper.GetTrack(0, 0)
    reaper.TrackFX_Show(tr, 0, 3) -- (its own window, floating)
    log("window shown: " .. tostring(reaper.TrackFX_GetOpen(tr, 0)))
    if os.getenv("PUNG_LATCH") then -- (automation written while it plays: a drag in the window is the host's own move)
      reaper.SetMediaTrackInfo_Value(tr, "I_AUTOMODE", 4)
      reaper.SetEditCurPos(0, false, false)
      reaper.OnPlayButton()
      log("playing, the track in latch")
    end
    stage = 31
  elseif stage == 31 and t > 4 + hold then
    local tr = reaper.GetTrack(0, 0)
    local i, pname = control(tr, 0)
    local _, undo = reaper.Undo_CanUndo2(0)
    if os.getenv("PUNG_LATCH") then
      reaper.OnStopButton()
      local env = reaper.GetFXEnvelope(tr, 0, i, false)
      log("Timbre's automation: " .. (env and reaper.CountEnvelopePoints(env) or 0) .. " points written")
    end
    local ok, ttr, tfx, tpar = reaper.GetLastTouchedFX()
    local _, tname = reaper.TrackFX_GetParamName(tr, 0, tpar or 0, "")
    log(string.format("before closing: %s = %.2f, REAPER's last undo step: %s, last touched: %s", pname, reaper.TrackFX_GetParamNormalized(tr, 0, i), tostring(undo), ok and tname or "nothing"))
    reaper.TrackFX_Show(tr, 0, 2)
    log("window closed")
    stage = 99
  elseif stage == 99 then
    log("done")
    reaper.Main_OnCommand(40004, 0) -- quit
    return
  end
  reaper.defer(step)
end

reaper.defer(step)
