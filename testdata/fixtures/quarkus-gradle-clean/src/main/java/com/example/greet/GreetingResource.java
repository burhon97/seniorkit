package com.example.greet;

import jakarta.validation.constraints.NotBlank;
import jakarta.validation.constraints.Size;
import jakarta.ws.rs.GET;
import jakarta.ws.rs.Path;
import jakarta.ws.rs.Produces;
import jakarta.ws.rs.QueryParam;
import jakarta.ws.rs.core.MediaType;

@Path("/greet")
public class GreetingResource {
  private final GreetingService service;

  public GreetingResource(GreetingService service) {
    this.service = service;
  }

  public record Greeting(String message) {}

  @GET
  @Produces(MediaType.APPLICATION_JSON)
  public Greeting greet(@QueryParam("name") @NotBlank @Size(max = 64) String name) {
    return new Greeting(service.greet(name));
  }
}
