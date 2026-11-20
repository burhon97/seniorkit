# frozen_string_literal: true

# Invoice totals in integer cents, so rounding never loses money.
class Invoice
  Line = Struct.new(:description, :unit_cents, :quantity, keyword_init: true)

  def initialize(lines)
    raise ArgumentError, "an invoice needs at least one line" if lines.empty?

    @lines = lines.freeze
  end

  def total_cents
    @lines.sum { |line| line.unit_cents * line.quantity }
  end
end
