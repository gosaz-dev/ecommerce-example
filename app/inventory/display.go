package inventory

// Available returns sellable stock (on_hand - reserved) for Admin ListDisplay.
func (s StockItem) Available() int32 {
	avail := s.OnHand - s.Reserved
	if avail < 0 {
		return 0
	}
	return avail
}
