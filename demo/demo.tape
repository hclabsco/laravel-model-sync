# Records demo/demo.gif from a real run. Prepare once: create a Laravel Go
# application named shop, install the package as the README says, commit it to
# git, and point DATABASE_URL at an empty PostgreSQL database.
# Then, from the repository root:
#   DEMO_APP=/path/to/shop DATABASE_URL=postgres://... vhs demo/demo.tape

Output demo/demo.gif

Require laravel
Require git

Set Shell bash
Set FontSize 14
Set Width 1280
Set Height 440
Set Padding 18
Set TypingSpeed 30ms
Set Theme "GitHub Dark"

Hide
Type "cd $DEMO_APP && $OLDPWD/demo/prepare.sh && export GIT_PAGER=cat PS1='\[\e[1;36m\]shop\[\e[0m\] $ ' && clear"
Enter
Sleep 4s
Show

Type "cat database/migrations/2026_12_16_090000_add_phone_to_users_table.go"
Enter
Sleep 2.5s
Type "laravel migrate"
Enter
Sleep 3s
Hide
Type "clear"
Enter
Show
Type "laravel modelsync:check"
Enter
Sleep 4s
Type "laravel modelsync:sync --table users"
Enter
Sleep 2.5s
Type "git diff models/user.go"
Enter
Sleep 3.5s
Type "laravel modelsync:check"
Enter
Sleep 3s
