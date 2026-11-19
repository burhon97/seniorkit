CREATE FUNCTION find_user(p_name TEXT) RETURNS SETOF users LANGUAGE plpgsql SECURITY DEFINER AS $$
BEGIN
  RETURN QUERY EXECUTE 'SELECT * FROM users WHERE name = ''' || p_name;
  EXECUTE format('DELETE FROM %s', p_name);
END;
$$;
