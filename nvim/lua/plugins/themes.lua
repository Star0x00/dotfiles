--=============================================================================
-- Theme
--=============================================================================
-- Ayu, transparent background. `:colorscheme ayu` follows 'background':
-- light -> ayu light, dark -> ayu dark; `mirage = true` picks ayu mirage for
-- dark instead.

require('ayu').setup {
  mirage = false,
  terminal = true,
  overrides = {
    -- transparent background
    Normal = { bg = 'None' },
    NormalFloat = { bg = 'None' },
    ColorColumn = { bg = 'None' },
    SignColumn = { bg = 'None' },
    Folded = { bg = 'None' },
    FoldColumn = { bg = 'None' },
    CursorLine = { bg = 'None' },
    CursorColumn = { bg = 'None' },
    VertSplit = { bg = 'None' },
  },
}
vim.cmd.colorscheme 'ayu'

--[[ Catppuccin, unused: the palette was repainted to ayu (latte -> ayu light,
-- mocha -> ayu dark) before switching to neovim-ayu. To bring it back, drop the
-- comment markers, swap the `colorscheme` line above for the catppuccin one
-- below, and run `:CatppuccinCompile` -- compiled flavours are not invalidated
-- automatically.

local ayu = {
  light = {
    bg = '#F8F9FA',
    panel = '#F3F4F5',
    line = '#E7EAED',
    fg = '#5C6166',
    ui = '#8A9199',
    comment = '#ABADB1',
    gutter = '#CCCFD3',
    gutter_active = '#A0A6AC',
    accent = '#FFAA33',
    func = '#F2AE49',
    entity = '#399EE6',
    tag = '#55B4D4',
    string = '#86B300',
    regexp = '#4CBF99',
    markup = '#F07171',
    keyword = '#FA8D3E',
    constant = '#A37ACC',
    operator = '#ED9366',
    error = '#E65050',
  },
  dark = {
    bg = '#0B0E14',
    panel = '#0F131A',
    line = '#11151C',
    fg = '#BFBDB6',
    ui = '#565B66',
    comment = '#636A72',
    gutter = '#454B55',
    gutter_active = '#626975',
    accent = '#E6B450',
    func = '#FFB454',
    entity = '#59C2FF',
    tag = '#39BAE6',
    string = '#AAD94C',
    regexp = '#95E6CB',
    markup = '#F07178',
    keyword = '#FF8F40',
    constant = '#D2A6FF',
    operator = '#F29668',
    error = '#D95757',
  },
}

-- ayu role -> catppuccin palette key
local function palette(p)
  return {
    base = p.bg,
    mantle = p.panel,
    crust = p.line,
    text = p.fg,
    subtext1 = p.fg,
    subtext0 = p.ui,
    overlay2 = p.comment,
    overlay1 = p.ui,
    overlay0 = p.gutter,
    surface2 = p.gutter_active,
    surface1 = p.line,
    surface0 = p.line,
    red = p.error,
    maroon = p.markup,
    peach = p.constant,
    yellow = p.accent,
    green = p.string,
    teal = p.regexp,
    sky = p.operator,
    sapphire = p.entity,
    blue = p.func,
    lavender = p.tag,
    mauve = p.keyword,
    pink = p.markup,
    flamingo = p.func,
    rosewater = p.accent,
  }
end

require('catppuccin').setup {
  flavour = 'auto', -- latte, frappe, macchiato, mocha
  background = { light = 'latte', dark = 'mocha' },
  transparent_background = true,
  float = {
    transparent = true,
    solid = false,
  },
  color_overrides = {
    latte = palette(ayu.light),
    mocha = palette(ayu.dark),
  },
}
]]

require('rose-pine').setup {
  variant = 'auto', -- auto, main, moon, or dawn
  dark_variant = 'moon', -- main, moon, or dawn
  dim_inactive_windows = false,
  extend_background_behind_borders = true,

  enable = {
    terminal = true,
    legacy_highlights = true, -- Improve compatibility for previous versions of Neovim
    migrations = true, -- Handle deprecated options automatically
  },

  styles = {
    bold = true,
    italic = true,
    transparency = true,
  },
}
-- vim.cmd.colorscheme 'catppuccin'

require('mini.tabline').setup()

-- lualine, using ayu's lualine theme.
-- Section separators are the rounded half-circle glyphs (U+E0B4 / U+E0B2),
-- written as escapes because private-use-area chars get stripped by tooling.
-- lualine has no built-in LSP component.
local function lsp_status()
  local names = {}
  for _, client in ipairs(vim.lsp.get_clients { bufnr = 0 }) do
    names[#names + 1] = client.name
  end
  if #names == 0 then
    return ''
  end
  return 'Lsp ' .. names[1] .. (#names > 1 and (' +' .. (#names - 1)) or '')
end

require('lualine').setup {
  options = {
    theme = 'ayu',
    component_separators = ' ',
  },
  sections = {
    lualine_a = { 'mode' },
    lualine_b = { 'progress', 'location' },
    lualine_c = {
      {
        'diagnostics',
        symbols = { error = '● ', warn = '● ', info = '● ', hint = '● ' },
      },
    },
    lualine_x = { lsp_status },
    lualine_y = { 'filename' },
    lualine_z = { 'filetype' },
  },
}
