from pkg.user import UserService, get_user_by_id

print(get_user_by_id(1), UserService().find_all())
