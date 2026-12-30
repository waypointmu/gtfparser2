; Flee when badly hurt, and count the fights.  /load combat.tf
/set fights=0
/def -mregexp -t"^HP: (\d+)" hp_watch = \
    /if ({P1} < 20) \
        flee%; \
    /endif
/def -t"You attack *" count_fight = /test ++fights
/def fights = /echo %{fights} fights so far.
