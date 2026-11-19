const { request } = require("graphql-request");

async function loadUser(id) {
  return request("/graphql", `query { user(id: "${id}") { name } }`);
}
module.exports = { loadUser };
