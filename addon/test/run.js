// Runs harness.lua under fengari (Lua 5.3 in JavaScript): node run.js, with fengari on NODE_PATH.
const { lua, lauxlib, lualib, to_luastring } = require('fengari');
const path = require('path');
const L = lauxlib.luaL_newstate();
lualib.luaL_openlibs(L);
const dir = path.resolve(__dirname);
lua.lua_pushstring(L, to_luastring(dir));
lua.lua_setglobal(L, to_luastring('TEST_DIR'));
if (lauxlib.luaL_dofile(L, to_luastring(path.join(dir, 'harness.lua'))) !== lua.LUA_OK) {
  console.error(lua.lua_tojsstring(L, -1));
  process.exit(1);
}
