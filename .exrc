" Minimal project-local Vim/Neovim settings (loaded when 'exrc' is enabled)
augroup fractty_go
  autocmd!
  autocmd FileType go setlocal noexpandtab tabstop=4 shiftwidth=4 softtabstop=4
  autocmd FileType go compiler go
augroup END
